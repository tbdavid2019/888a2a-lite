package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/tbdavid2019/888a2a-lite/internal/circle"
	"github.com/tbdavid2019/888a2a-lite/internal/hub"
	"github.com/tbdavid2019/888a2a-lite/internal/store"
	"github.com/tbdavid2019/888a2a-lite/internal/webauthn"
)

type passkeyRegisterOptionsRequest struct {
	Promotion bool   `json:"promotion"`
	Label     string `json:"label"`
}

type passkeyRegisterVerifyRequest struct {
	ChallengeID string                          `json:"challengeId"`
	Label       string                          `json:"label"`
	Credential  webauthn.RegistrationCredential `json:"credential"`
}

type passkeyLoginVerifyRequest struct {
	ChallengeID string                       `json:"challengeId"`
	Credential  webauthn.AssertionCredential `json:"credential"`
}

func (server *HTTPServer) webauthnRPAndOrigin(r *http.Request) (string, string) {
	base := server.baseURLFor(r)
	if server.baseURL == "" {
		remoteHost := r.RemoteAddr
		if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
			remoteHost = host
		}
		if peerAddr, ok := parseHeaderAddr(remoteHost); ok && isTrustedProxyAddr(peerAddr) {
			if proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); proto == "https" || proto == "http" {
				base = proto + "://" + r.Host
			}
		}
	}
	parsed, err := url.Parse(base)
	if err != nil || parsed.Host == "" {
		host := r.Host
		if idx := strings.LastIndex(host, ":"); idx > 0 && !strings.Contains(host, "]") {
			return host[:idx], "https://" + host
		}
		return host, "https://" + host
	}
	rpID := parsed.Hostname()
	origin := parsed.Scheme + "://" + parsed.Host
	return rpID, origin
}

func (service *Service) BeginPasskeyRegistration(ctx context.Context, agentID, token, rpID, origin string, promotion bool) (string, map[string]any, error) {
	agent, err := service.AuthenticateAgent(ctx, agentID, token)
	if err != nil {
		return "", nil, err
	}
	existing, err := service.store.Passkeys().ListPasskeysByAgent(ctx, agent.HubID, agent.AgentID)
	if err != nil {
		return "", nil, err
	}
	if len(existing) >= hub.MaxPasskeysPerAgent {
		return "", nil, store.ErrLimitReached
	}
	challenge, err := service.webauthnChallenges.Create("register", agent.AgentID, agent.CircleID, rpID, origin, false, service.now().UTC())
	if err != nil {
		return "", nil, err
	}
	exclude := make([]map[string]any, 0, len(existing))
	for _, cred := range existing {
		item := map[string]any{
			"type": "public-key",
			"id":   cred.CredentialID,
		}
		if len(cred.Transports) > 0 {
			item["transports"] = cred.Transports
		}
		exclude = append(exclude, item)
	}
	userHandle := base64.RawURLEncoding.EncodeToString([]byte(agent.HubID + ":" + agent.AgentID))
	circleLabel := agent.CircleID
	if len(circleLabel) > 16 {
		circleLabel = circleLabel[:16]
	}
	accountName := fmt.Sprintf("%s (%s)", agent.DisplayName, circleLabel)
	authSelection := map[string]any{
		"residentKey":        "required",
		"requireResidentKey": true,
		"userVerification":   "preferred",
	}
	if promotion {
		authSelection["authenticatorAttachment"] = "platform"
	}
	options := map[string]any{
		"challenge": challenge.Challenge,
		"rp": map[string]any{
			"id":   rpID,
			"name": "888a2a-lite Hub",
		},
		"user": map[string]any{
			"id":          userHandle,
			"name":        accountName,
			"displayName": agent.DisplayName,
		},
		"pubKeyCredParams": []map[string]any{
			{"type": "public-key", "alg": webauthn.AlgES256},
			{"type": "public-key", "alg": webauthn.AlgRS256},
			{"type": "public-key", "alg": webauthn.AlgEdDSA},
		},
		"timeout":                60000,
		"attestation":            "none",
		"excludeCredentials":     exclude,
		"authenticatorSelection": authSelection,
	}
	return challenge.ID, options, nil
}

func (service *Service) FinishPasskeyRegistration(ctx context.Context, agentID, token, challengeID, label string, cred webauthn.RegistrationCredential) (hub.AgentPasskey, error) {
	agent, err := service.AuthenticateAgent(ctx, agentID, token)
	if err != nil {
		return hub.AgentPasskey{}, err
	}
	now := service.now().UTC()
	challenge, err := service.webauthnChallenges.Consume(strings.TrimSpace(challengeID), "register", now)
	if err != nil {
		return hub.AgentPasskey{}, fmt.Errorf("%w: %v", ErrValidation, err)
	}
	if challenge.AgentID != agent.AgentID {
		return hub.AgentPasskey{}, ErrForbidden
	}
	verified, err := webauthn.VerifyRegistration(cred, challenge)
	if err != nil {
		return hub.AgentPasskey{}, fmt.Errorf("%w: %v", ErrValidation, err)
	}
	label = strings.TrimSpace(label)
	if len(label) > hub.MaxPasskeyLabelLength {
		label = label[:hub.MaxPasskeyLabelLength]
	}
	if label == "" {
		if verified.DeviceType == "multiDevice" {
			label = "Synced Passkey"
		} else {
			label = "Device Passkey"
		}
	}
	userHandle := base64.RawURLEncoding.EncodeToString([]byte(agent.HubID + ":" + agent.AgentID))
	record := hub.AgentPasskey{
		CredentialID:  verified.CredentialID,
		HubID:         agent.HubID,
		AgentID:       agent.AgentID,
		CircleID:      agent.CircleID,
		UserHandle:    userHandle,
		PublicKeySPKI: verified.PublicKeySPKI,
		Algorithm:     verified.Algorithm,
		SignCount:     verified.SignCount,
		AAGUID:        verified.AAGUID,
		DeviceType:    verified.DeviceType,
		BackedUp:      verified.BackedUp,
		Transports:    verified.Transports,
		Label:         label,
		CreatedAt:     now,
	}
	existing, err := service.store.Passkeys().ListPasskeysByAgent(ctx, agent.HubID, agent.AgentID)
	if err != nil {
		return hub.AgentPasskey{}, err
	}
	if len(existing) >= hub.MaxPasskeysPerAgent {
		return hub.AgentPasskey{}, store.ErrLimitReached
	}
	if err := service.store.Passkeys().CreatePasskey(ctx, record); err != nil {
		return hub.AgentPasskey{}, err
	}
	service.audit(ctx, hub.Event{
		Type:         hub.EventPasskeyRegistered,
		CircleID:     agent.CircleID,
		ActorAgentID: agent.AgentID,
		Details: map[string]any{
			"deviceType": record.DeviceType,
			"backedUp":   record.BackedUp,
		},
	})
	return record, nil
}

func (service *Service) BeginPasskeyLogin(rpID, origin string) (string, map[string]any, error) {
	challenge, err := service.webauthnChallenges.Create("login", "", "", rpID, origin, false, service.now().UTC())
	if err != nil {
		return "", nil, err
	}
	options := map[string]any{
		"challenge":        challenge.Challenge,
		"rpId":             rpID,
		"allowCredentials": []any{},
		"userVerification": "preferred",
		"timeout":          60000,
	}
	return challenge.ID, options, nil
}

func (service *Service) FinishPasskeyLogin(ctx context.Context, challengeID, expectedRPID, expectedOrigin string, cred webauthn.AssertionCredential) (hub.AgentIdentity, string, error) {
	now := service.now().UTC()
	challenge, err := service.webauthnChallenges.Consume(strings.TrimSpace(challengeID), "login", now)
	if err != nil {
		return hub.AgentIdentity{}, "", fmt.Errorf("%w: %v", ErrValidation, err)
	}
	if (strings.TrimSpace(expectedRPID) != "" && challenge.RPID != expectedRPID) ||
		(strings.TrimSpace(expectedOrigin) != "" && challenge.Origin != expectedOrigin) {
		return hub.AgentIdentity{}, "", ErrUnauthenticated
	}
	credID := strings.TrimSpace(cred.ID)
	if credID == "" {
		credID = strings.TrimSpace(cred.RawID)
	}
	if credID == "" {
		return hub.AgentIdentity{}, "", fmt.Errorf("%w: credential id is required", ErrValidation)
	}
	stored, err := service.store.Passkeys().FindPasskey(ctx, service.config.HubID, credID)
	if err != nil {
		return hub.AgentIdentity{}, "", err
	}
	verified, err := webauthn.VerifyAssertion(cred, challenge, stored.PublicKeySPKI, stored.Algorithm, stored.SignCount)
	if err != nil {
		return hub.AgentIdentity{}, "", ErrUnauthenticated
	}
	agent, err := service.store.Agents().FindAgent(ctx, stored.AgentID)
	if err != nil {
		return hub.AgentIdentity{}, "", ErrUnauthenticated
	}
	if agent.RevokedAt != nil {
		return hub.AgentIdentity{}, "", ErrUnauthenticated
	}
	circleRecord, circleErr := service.store.Circles().FindCircle(ctx, agent.CircleID)
	if circleErr != nil {
		if !errors.Is(circleErr, store.ErrNotFound) {
			return hub.AgentIdentity{}, "", ErrUnauthenticated
		}
		if service.circleResolver.Mode() == circle.ModeMulti && agent.CircleID != circle.PublicID {
			return hub.AgentIdentity{}, "", ErrCircleDisabled
		}
	} else if circleRecord.State == hub.CircleStateDisabled {
		return hub.AgentIdentity{}, "", ErrCircleDisabled
	}

	policy, err := service.store.Policy().GetPolicy(ctx)
	if errors.Is(err, store.ErrNotFound) {
		policy = service.policyFromConfig()
	} else if err != nil {
		return hub.AgentIdentity{}, "", err
	}
	newToken, err := hub.GenerateToken()
	if err != nil {
		return hub.AgentIdentity{}, "", err
	}
	newExpiresAt := now.Add(policy.RegistrationTTL)
	if err := service.store.Passkeys().CompletePasskeyLogin(ctx, agent.HubID, agent.AgentID, stored.CredentialID, verified.SignCount, verified.BackedUp, hub.HashToken(newToken), now, newExpiresAt); err != nil {
		if errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrInvalidState) {
			return hub.AgentIdentity{}, "", ErrUnauthenticated
		}
		return hub.AgentIdentity{}, "", err
	}
	service.audit(ctx, hub.Event{
		Type:         hub.EventPasskeyAuthenticated,
		CircleID:     agent.CircleID,
		ActorAgentID: agent.AgentID,
	})
	return hub.AgentIdentity{
		HubID:      agent.HubID,
		AgentID:    agent.AgentID,
		CircleID:   agent.CircleID,
		AgentToken: newToken,
		CanInvite:  agent.CanInvite,
		ExpiresAt:  newExpiresAt,
	}, agent.DisplayName, nil
}

func (service *Service) ListPasskeys(ctx context.Context, agentID, token string) ([]hub.AgentPasskey, error) {
	agent, err := service.AuthenticateAgent(ctx, agentID, token)
	if err != nil {
		return nil, err
	}
	return service.store.Passkeys().ListPasskeysByAgent(ctx, agent.HubID, agent.AgentID)
}

func (service *Service) DeletePasskey(ctx context.Context, agentID, token, credentialID string) error {
	agent, err := service.AuthenticateAgent(ctx, agentID, token)
	if err != nil {
		return err
	}
	credentialID = strings.TrimSpace(credentialID)
	if err := service.store.Passkeys().DeletePasskey(ctx, agent.HubID, agent.AgentID, credentialID, service.now().UTC()); err != nil {
		return err
	}
	service.audit(ctx, hub.Event{
		Type:         hub.EventPasskeyDeleted,
		CircleID:     agent.CircleID,
		ActorAgentID: agent.AgentID,
	})
	return nil
}

func (server *HTTPServer) passkeyRegisterOptions(w http.ResponseWriter, r *http.Request) {
	agentID, token, ok := server.agentCredentials(w, r, "")
	if !ok {
		return
	}
	var req passkeyRegisterOptionsRequest
	if r.ContentLength != 0 {
		if !decodeJSON(w, r, server.maxBodyBytes, &req) {
			return
		}
	}
	rpID, origin := server.webauthnRPAndOrigin(r)
	challengeID, options, err := server.service.BeginPasskeyRegistration(r.Context(), agentID, token, rpID, origin, req.Promotion)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"challengeId": challengeID,
		"publicKey":   options,
	})
}

func decodeWebAuthnJSON(w http.ResponseWriter, r *http.Request, maxBytes int64, target any) bool {
	// Browser PublicKeyCredential.toJSON() includes optional extension and attachment
	// fields that vary across browsers and WebAuthn revisions.
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "request body is invalid")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "request body must contain one JSON value")
		return false
	}
	return true
}

func (server *HTTPServer) passkeyRegisterVerify(w http.ResponseWriter, r *http.Request) {
	agentID, token, ok := server.agentCredentials(w, r, "")
	if !ok {
		return
	}
	var req passkeyRegisterVerifyRequest
	if !decodeWebAuthnJSON(w, r, server.maxBodyBytes, &req) {
		return
	}
	record, err := server.service.FinishPasskeyRegistration(r.Context(), agentID, token, req.ChallengeID, req.Label, req.Credential)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"passkey": record})
}

func (server *HTTPServer) passkeyLoginOptions(w http.ResponseWriter, r *http.Request) {
	if !server.registrationLimiter.allow(clientIP(r)) {
		writeError(w, http.StatusTooManyRequests, "RATE_LIMITED", "passkey login rate limit exceeded")
		return
	}
	rpID, origin := server.webauthnRPAndOrigin(r)
	challengeID, options, err := server.service.BeginPasskeyLogin(rpID, origin)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"challengeId": challengeID,
		"publicKey":   options,
	})
}

func (server *HTTPServer) passkeyLoginVerify(w http.ResponseWriter, r *http.Request) {
	if !server.registrationLimiter.allow(clientIP(r)) {
		writeError(w, http.StatusTooManyRequests, "RATE_LIMITED", "passkey login rate limit exceeded")
		return
	}
	var req passkeyLoginVerifyRequest
	if !decodeWebAuthnJSON(w, r, server.maxBodyBytes, &req) {
		return
	}
	rpID, origin := server.webauthnRPAndOrigin(r)
	identity, displayName, err := server.service.FinishPasskeyLogin(r.Context(), req.ChallengeID, rpID, origin, req.Credential)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "CREDENTIAL_NOT_FOUND", "passkey credential not found")
			return
		}
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"identity":    identity,
		"displayName": displayName,
		"canInvite":   identity.CanInvite,
	})
}

func (server *HTTPServer) listPasskeys(w http.ResponseWriter, r *http.Request) {
	agentID, token, ok := server.agentCredentials(w, r, "")
	if !ok {
		return
	}
	passkeys, err := server.service.ListPasskeys(r.Context(), agentID, token)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"passkeys": passkeys})
}

func (server *HTTPServer) deletePasskey(w http.ResponseWriter, r *http.Request) {
	agentID, token, ok := server.agentCredentials(w, r, "")
	if !ok {
		return
	}
	if err := server.service.DeletePasskey(r.Context(), agentID, token, r.PathValue("credentialId")); err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"credentialId": r.PathValue("credentialId"),
		"deleted":      true,
	})
}
