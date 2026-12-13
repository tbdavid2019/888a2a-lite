package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/tbdavid2019/888a2a-lite/internal/circle"
	"github.com/tbdavid2019/888a2a-lite/internal/hub"
	"github.com/tbdavid2019/888a2a-lite/internal/store"
)

type CircleInviteCreateInput struct {
	Label      string `json:"label"`
	TTLSeconds int    `json:"ttlSeconds"`
}

type CircleInviteCreateResult struct {
	Invite      hub.CircleInvite `json:"invite"`
	InviteToken string           `json:"inviteToken"`
}

func (service *Service) RegisterWithInviteToken(ctx context.Context, declaration hub.AgentDeclaration, inviteToken string) (hub.AgentIdentity, bool, error) {
	service.circleMu.Lock()
	defer service.circleMu.Unlock()

	if err := hub.ValidateDeclaration(declaration); err != nil {
		return hub.AgentIdentity{}, false, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	inviteToken = strings.TrimSpace(inviteToken)
	if !hub.IsInviteToken(inviteToken) {
		return hub.AgentIdentity{}, false, ErrUnauthenticated
	}
	policy, err := service.store.Policy().GetPolicy(ctx)
	if errors.Is(err, store.ErrNotFound) {
		policy = service.policyFromConfig()
		if err := service.store.Policy().SavePolicy(ctx, policy); err != nil {
			return hub.AgentIdentity{}, false, err
		}
	} else if err != nil {
		return hub.AgentIdentity{}, false, err
	}
	if !policy.RegistrationEnabled {
		return hub.AgentIdentity{}, false, ErrRegistrationDisabled
	}

	now := service.now().UTC()
	tokenHash := hub.HashToken(inviteToken)
	invite, err := service.store.CircleInvites().FindCircleInviteByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return hub.AgentIdentity{}, false, ErrUnauthenticated
		}
		return hub.AgentIdentity{}, false, err
	}
	if invite.HubID != policy.HubID {
		return hub.AgentIdentity{}, false, ErrInvitationInvalid
	}

	circleRecord, err := service.store.Circles().FindCircle(ctx, invite.CircleID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return hub.AgentIdentity{}, false, ErrCircleDisabled
		}
		return hub.AgentIdentity{}, false, err
	}
	if circleRecord.State == hub.CircleStateDisabled {
		return hub.AgentIdentity{}, false, ErrCircleDisabled
	}

	if invite.EffectiveState(now) == hub.CircleInviteUsed && invite.UsedByAgentID != "" && now.Before(invite.ExpiresAt) {
		existing, findErr := service.store.Agents().FindAgentByRegistrationKey(ctx, invite.CircleID, declaration.RegistrationIdempotency)
		if findErr == nil &&
			existing.AgentID == invite.UsedByAgentID &&
			existing.RevokedAt == nil &&
			existing.ExpiresAt.After(now) &&
			now.Sub(existing.CreatedAt) <= 10*time.Minute &&
			(strings.TrimSpace(declaration.DisplayName) == "" || existing.DisplayName == strings.TrimSpace(declaration.DisplayName)) {
			newToken, tokErr := hub.GenerateToken()
			if tokErr != nil {
				return hub.AgentIdentity{}, false, tokErr
			}
			recovered, rotErr := service.store.Agents().RecoverUnauthenticatedAgentToken(
				ctx,
				existing.AgentID,
				invite.CircleID,
				hub.HashToken(declaration.RegistrationIdempotency),
				existing.TokenHash,
				hub.HashToken(newToken),
				now,
				now.Add(-10*time.Minute),
			)
			if rotErr != nil {
				if errors.Is(rotErr, store.ErrInvalidState) || errors.Is(rotErr, store.ErrNotFound) {
					return hub.AgentIdentity{}, false, ErrInvitationInvalid
				}
				return hub.AgentIdentity{}, false, rotErr
			}
			service.audit(ctx, hub.Event{Type: hub.EventAgentRegistrationRetry, CircleID: recovered.CircleID, ActorAgentID: recovered.AgentID})
			return hub.AgentIdentity{
				HubID:      recovered.HubID,
				AgentID:    recovered.AgentID,
				CircleID:   recovered.CircleID,
				AgentToken: newToken,
				CanInvite:  recovered.CanInvite,
				ExpiresAt:  recovered.ExpiresAt,
			}, true, nil
		}
		if findErr != nil && !errors.Is(findErr, store.ErrNotFound) {
			return hub.AgentIdentity{}, false, findErr
		}
		return hub.AgentIdentity{}, false, ErrInvitationInvalid
	}
	if invite.EffectiveState(now) != hub.CircleInviteActive {
		return hub.AgentIdentity{}, false, ErrInvitationInvalid
	}

	if existing, findErr := service.store.Agents().FindAgentByRegistrationKey(ctx, invite.CircleID, declaration.RegistrationIdempotency); findErr == nil {
		service.audit(ctx, hub.Event{Type: hub.EventAgentRegistrationRetry, CircleID: existing.CircleID, ActorAgentID: existing.AgentID})
		return hub.AgentIdentity{
			HubID:     existing.HubID,
			AgentID:   existing.AgentID,
			CircleID:  existing.CircleID,
			CanInvite: existing.CanInvite,
			ExpiresAt: existing.ExpiresAt,
		}, true, nil
	} else if !errors.Is(findErr, store.ErrNotFound) {
		return hub.AgentIdentity{}, false, findErr
	}

	_, _, _ = service.pruneStaleResourcesLocked(ctx, now)
	count, err := service.store.Agents().CountAgents(ctx)
	if err != nil {
		return hub.AgentIdentity{}, false, err
	}
	if count >= policy.MaxRegisteredAgents {
		return hub.AgentIdentity{}, false, ErrAgentLimit
	}

	token, err := hub.GenerateToken()
	if err != nil {
		return hub.AgentIdentity{}, false, err
	}
	agentID, err := generateAgentID()
	if err != nil {
		return hub.AgentIdentity{}, false, err
	}

	leaseExpiresAt := now.Add(service.config.PeerLease)
	agent := hub.RegisteredAgent{
		HubID:               policy.HubID,
		AgentID:             agentID,
		CircleID:            invite.CircleID,
		RegistrationKeyHash: hub.HashToken(declaration.RegistrationIdempotency),
		TokenHash:           hub.HashToken(token),
		DisplayName:         strings.TrimSpace(declaration.DisplayName),
		ProviderFamily:      strings.TrimSpace(declaration.ProviderFamily),
		TransportID:         strings.TrimSpace(declaration.TransportID),
		Capabilities:        append([]string(nil), declaration.Capabilities...),
		CanInvite:           false,
		InvitedBy:           invite.CreatedBy,
		State:               hub.AgentStateOnline,
		LastSeenAt:          now,
		LeaseExpiresAt:      leaseExpiresAt,
		ExpiresAt:           now.Add(policy.RegistrationTTL),
		CreatedAt:           now,
	}

	var consumed hub.CircleInvite
	err = service.store.WithTransaction(ctx, func(tx store.TxStore) error {
		var consumeErr error
		consumed, consumeErr = tx.CircleInvites().ConsumeCircleInvite(ctx, policy.HubID, tokenHash, agentID, now)
		if consumeErr != nil {
			if errors.Is(consumeErr, store.ErrInvalidState) || errors.Is(consumeErr, store.ErrNotFound) {
				return ErrInvitationInvalid
			}
			return consumeErr
		}
		return tx.Agents().CreateAgent(ctx, agent)
	})
	if err != nil {
		return hub.AgentIdentity{}, false, err
	}

	service.audit(ctx, hub.Event{
		Type:         hub.EventCircleInviteUsed,
		CircleID:     agent.CircleID,
		ActorAgentID: agent.AgentID,
		Details: map[string]any{
			"inviteId":  consumed.InviteID,
			"createdBy": consumed.CreatedBy,
		},
	})
	service.audit(ctx, hub.Event{
		Type:         hub.EventAgentRegistered,
		CircleID:     agent.CircleID,
		ActorAgentID: agent.AgentID,
		Details:      map[string]any{"viaInvite": true},
	})
	return hub.AgentIdentity{
		HubID:      agent.HubID,
		AgentID:    agent.AgentID,
		CircleID:   agent.CircleID,
		AgentToken: token,
		CanInvite:  agent.CanInvite,
		ExpiresAt:  agent.ExpiresAt,
	}, false, nil
}

func (service *Service) CreateCircleInvite(ctx context.Context, agentID, token string, input CircleInviteCreateInput) (CircleInviteCreateResult, error) {
	agent, err := service.AuthenticateAgent(ctx, agentID, token)
	if err != nil {
		return CircleInviteCreateResult{}, err
	}
	if !agent.CanInvite {
		return CircleInviteCreateResult{}, ErrForbidden
	}
	if service.circleResolver.Mode() == circle.ModeMulti && agent.CircleID == circle.PublicID {
		return CircleInviteCreateResult{}, fmt.Errorf("%w: public circle does not require invite tokens", ErrValidation)
	}
	return service.createCircleInviteForCircle(ctx, agent.HubID, agent.CircleID, agent.AgentID, input)
}

func (service *Service) AdminCreateCircleInvite(ctx context.Context, operatorToken, circleID string, input CircleInviteCreateInput) (CircleInviteCreateResult, error) {
	if err := service.AuthenticateOperator(operatorToken); err != nil {
		return CircleInviteCreateResult{}, err
	}
	circleID = strings.TrimSpace(circleID)
	if circleID == "" {
		return CircleInviteCreateResult{}, fmt.Errorf("%w: circleId is required", ErrValidation)
	}
	if service.circleResolver.Mode() == circle.ModeMulti && circleID == circle.PublicID {
		return CircleInviteCreateResult{}, fmt.Errorf("%w: public circle does not require invite tokens", ErrValidation)
	}
	circleRecord, err := service.store.Circles().FindCircle(ctx, circleID)
	if err != nil {
		return CircleInviteCreateResult{}, err
	}
	if circleRecord.State == hub.CircleStateDisabled {
		return CircleInviteCreateResult{}, ErrCircleDisabled
	}
	return service.createCircleInviteForCircle(ctx, circleRecord.HubID, circleRecord.CircleID, "operator", input)
}

func (service *Service) createCircleInviteForCircle(ctx context.Context, hubID, circleID, createdBy string, input CircleInviteCreateInput) (CircleInviteCreateResult, error) {
	label := strings.TrimSpace(input.Label)
	if len(label) > hub.MaxInviteLabelLength {
		return CircleInviteCreateResult{}, fmt.Errorf("%w: label exceeds %d bytes", ErrValidation, hub.MaxInviteLabelLength)
	}
	ttl := hub.DefaultInviteTTL
	if input.TTLSeconds < 0 {
		return CircleInviteCreateResult{}, fmt.Errorf("%w: ttlSeconds must be between %d and %d", ErrValidation, int(hub.MinInviteTTL.Seconds()), int(hub.MaxInviteTTL.Seconds()))
	}
	if input.TTLSeconds > 0 {
		minSec := int(hub.MinInviteTTL.Seconds())
		maxSec := int(hub.MaxInviteTTL.Seconds())
		if input.TTLSeconds < minSec || input.TTLSeconds > maxSec {
			return CircleInviteCreateResult{}, fmt.Errorf("%w: ttlSeconds must be between %d and %d", ErrValidation, minSec, maxSec)
		}
		ttl = time.Duration(input.TTLSeconds) * time.Second
	}
	now := service.now().UTC()
	inviteID, err := hub.GenerateInviteID()
	if err != nil {
		return CircleInviteCreateResult{}, err
	}
	rawToken, err := hub.GenerateInviteToken()
	if err != nil {
		return CircleInviteCreateResult{}, err
	}
	invite := hub.CircleInvite{
		InviteID:  inviteID,
		HubID:     hubID,
		CircleID:  circleID,
		TokenHash: hub.HashToken(rawToken),
		Label:     label,
		CreatedBy: createdBy,
		MaxUses:   1,
		UsedCount: 0,
		State:     hub.CircleInviteActive,
		ExpiresAt: now.Add(ttl),
		CreatedAt: now,
	}
	err = service.store.WithTransaction(ctx, func(tx store.TxStore) error {
		activeCount, countErr := tx.CircleInvites().CountActiveCircleInvites(ctx, hubID, circleID, now)
		if countErr != nil {
			return countErr
		}
		if activeCount >= hub.MaxActiveInvitesPerCircle {
			return store.ErrLimitReached
		}
		return tx.CircleInvites().CreateCircleInvite(ctx, invite)
	})
	if err != nil {
		return CircleInviteCreateResult{}, err
	}
	service.audit(ctx, hub.Event{
		Type:         hub.EventCircleInviteCreated,
		CircleID:     circleID,
		ActorAgentID: createdBy,
		Details: map[string]any{
			"inviteId":   invite.InviteID,
			"ttlSeconds": int(ttl.Seconds()),
		},
	})
	return CircleInviteCreateResult{
		Invite:      invite,
		InviteToken: rawToken,
	}, nil
}

func (service *Service) ListCircleInvites(ctx context.Context, agentID, token string) ([]hub.CircleInvite, error) {
	agent, err := service.AuthenticateAgent(ctx, agentID, token)
	if err != nil {
		return nil, err
	}
	if !agent.CanInvite {
		return nil, ErrForbidden
	}
	return service.listCircleInvitesForCircle(ctx, agent.HubID, agent.CircleID)
}

func (service *Service) AdminListCircleInvites(ctx context.Context, operatorToken, circleID string) ([]hub.CircleInvite, error) {
	if err := service.AuthenticateOperator(operatorToken); err != nil {
		return nil, err
	}
	return service.listCircleInvitesForCircle(ctx, service.config.HubID, strings.TrimSpace(circleID))
}

func (service *Service) listCircleInvitesForCircle(ctx context.Context, hubID, circleID string) ([]hub.CircleInvite, error) {
	invites, err := service.store.CircleInvites().ListCircleInvites(ctx, hubID, circleID)
	if err != nil {
		return nil, err
	}
	now := service.now().UTC()
	for idx := range invites {
		invites[idx].State = invites[idx].EffectiveState(now)
	}
	return invites, nil
}

func (service *Service) RevokeCircleInvite(ctx context.Context, agentID, token, inviteID string) error {
	agent, err := service.AuthenticateAgent(ctx, agentID, token)
	if err != nil {
		return err
	}
	if !agent.CanInvite {
		return ErrForbidden
	}
	return service.revokeCircleInviteForCircle(ctx, agent.HubID, agent.CircleID, inviteID, agent.AgentID)
}

func (service *Service) AdminRevokeCircleInvite(ctx context.Context, operatorToken, circleID, inviteID string) error {
	if err := service.AuthenticateOperator(operatorToken); err != nil {
		return err
	}
	return service.revokeCircleInviteForCircle(ctx, service.config.HubID, strings.TrimSpace(circleID), inviteID, "operator")
}

func (service *Service) revokeCircleInviteForCircle(ctx context.Context, hubID, circleID, inviteID, actor string) error {
	service.circleMu.Lock()
	defer service.circleMu.Unlock()

	inviteID = strings.TrimSpace(inviteID)
	if inviteID == "" {
		return fmt.Errorf("%w: inviteId is required", ErrValidation)
	}
	if err := service.store.CircleInvites().RevokeCircleInvite(ctx, hubID, circleID, inviteID, service.now().UTC()); err != nil {
		return err
	}
	service.audit(ctx, hub.Event{
		Type:         hub.EventCircleInviteRevoked,
		CircleID:     circleID,
		ActorAgentID: actor,
		Details:      map[string]any{"inviteId": inviteID},
	})
	return nil
}

func inviteTokenFromRequest(r *http.Request) string {
	if candidate := strings.TrimSpace(r.Header.Get("X-Invite-Token")); candidate != "" {
		return candidate
	}
	if candidate := strings.TrimSpace(r.Header.Get("X-Hub-Key")); hub.IsInviteToken(candidate) {
		return candidate
	}
	return ""
}

func (server *HTTPServer) getAgentMe(w http.ResponseWriter, r *http.Request) {
	agentID, token, ok := server.agentCredentials(w, r, "")
	if !ok {
		return
	}
	agent, err := server.service.AuthenticateAgent(r.Context(), agentID, token)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"hubId":          agent.HubID,
		"agentId":        agent.AgentID,
		"circleId":       agent.CircleID,
		"displayName":    agent.DisplayName,
		"providerFamily": agent.ProviderFamily,
		"canInvite":      agent.CanInvite,
		"invitedBy":      agent.InvitedBy,
		"expiresAt":      agent.ExpiresAt,
	})
}

func (server *HTTPServer) createCircleInvite(w http.ResponseWriter, r *http.Request) {
	agentID, token, ok := server.agentCredentials(w, r, "")
	if !ok {
		return
	}
	var input CircleInviteCreateInput
	if r.ContentLength != 0 {
		if !decodeJSON(w, r, server.maxBodyBytes, &input) {
			return
		}
	}
	result, err := server.service.CreateCircleInvite(r.Context(), agentID, token, input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (server *HTTPServer) listCircleInvites(w http.ResponseWriter, r *http.Request) {
	agentID, token, ok := server.agentCredentials(w, r, "")
	if !ok {
		return
	}
	invites, err := server.service.ListCircleInvites(r.Context(), agentID, token)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invites": invites})
}

func (server *HTTPServer) revokeCircleInvite(w http.ResponseWriter, r *http.Request) {
	agentID, token, ok := server.agentCredentials(w, r, "")
	if !ok {
		return
	}
	if err := server.service.RevokeCircleInvite(r.Context(), agentID, token, r.PathValue("inviteId")); err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"inviteId": r.PathValue("inviteId"),
		"state":    hub.CircleInviteRevoked,
	})
}

func (server *HTTPServer) adminCreateCircleInvite(w http.ResponseWriter, r *http.Request) {
	token, ok := server.operatorToken(w, r)
	if !ok {
		return
	}
	var input CircleInviteCreateInput
	if r.ContentLength != 0 {
		if !decodeJSON(w, r, server.maxBodyBytes, &input) {
			return
		}
	}
	result, err := server.service.AdminCreateCircleInvite(r.Context(), token, r.PathValue("circleId"), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (server *HTTPServer) adminListCircleInvites(w http.ResponseWriter, r *http.Request) {
	token, ok := server.operatorToken(w, r)
	if !ok {
		return
	}
	invites, err := server.service.AdminListCircleInvites(r.Context(), token, r.PathValue("circleId"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invites": invites})
}

func (server *HTTPServer) adminRevokeCircleInvite(w http.ResponseWriter, r *http.Request) {
	token, ok := server.operatorToken(w, r)
	if !ok {
		return
	}
	if err := server.service.AdminRevokeCircleInvite(r.Context(), token, r.PathValue("circleId"), r.PathValue("inviteId")); err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"inviteId": r.PathValue("inviteId"),
		"state":    hub.CircleInviteRevoked,
	})
}
