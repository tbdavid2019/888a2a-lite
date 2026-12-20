package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/tbdavid2019/888a2a-lite/internal/circle"
	"github.com/tbdavid2019/888a2a-lite/internal/hub"
	"github.com/tbdavid2019/888a2a-lite/internal/store"
)

var (
	ErrGroupArchived     = errors.New("group is archived")
	ErrGroupLimit        = errors.New("group limit reached")
	ErrGroupUnavailable  = errors.New("group is unavailable")
	ErrInvitationInvalid = errors.New("invitation is invalid")
)

func (service *Service) CreateGroup(ctx context.Context, agentID, token string, input hub.CreateGroupInput) (hub.Group, error) {
	owner, err := service.AuthenticateAgent(ctx, agentID, token)
	if err != nil {
		return hub.Group{}, err
	}
	if err := hub.ValidateCreateGroup(input); err != nil {
		return hub.Group{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	groupID, err := generateGroupID()
	if err != nil {
		return hub.Group{}, err
	}
	now := service.now().UTC()
	group, err := service.store.Groups().CreateGroup(ctx, hub.Group{
		HubID: service.config.HubID, CircleID: owner.CircleID, GroupID: groupID, Name: strings.TrimSpace(input.Name),
		State: hub.GroupStateActive, OwnerAgentID: agentID, CreatedAt: now,
	})
	if err == nil {
		service.audit(ctx, hub.Event{Type: hub.EventGroupCreated, ActorAgentID: agentID, Details: map[string]any{"groupId": group.GroupID}})
	}
	return group, err
}

func (service *Service) ListGroups(ctx context.Context, agentID, token string) ([]hub.Group, error) {
	if _, err := service.AuthenticateAgent(ctx, agentID, token); err != nil {
		return nil, err
	}
	return service.store.Groups().ListGroups(ctx, agentID)
}

func (service *Service) GetGroup(ctx context.Context, agentID, token, groupID string) (hub.Group, []hub.GroupMember, error) {
	if _, err := service.requireGroupMember(ctx, agentID, token, groupID); err != nil {
		return hub.Group{}, nil, err
	}
	group, err := service.store.Groups().FindGroup(ctx, groupID)
	if err != nil {
		return hub.Group{}, nil, err
	}
	members, err := service.store.Groups().ListMembers(ctx, groupID)
	return group, members, err
}

func (service *Service) GetGroupCharter(ctx context.Context, agentID, token, groupID string) (hub.GroupCharter, error) {
	member, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return hub.GroupCharter{}, err
	}
	return service.store.GroupCharters().GetGroupCharter(ctx, service.config.HubID, member.CircleID, groupID)
}

func (service *Service) ListGroupCharterRevisions(ctx context.Context, agentID, token, groupID string) ([]hub.GroupCharter, error) {
	member, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return nil, err
	}
	return service.store.GroupCharters().ListGroupCharterRevisions(ctx, service.config.HubID, member.CircleID, groupID)
}

func (service *Service) PutGroupCharter(ctx context.Context, agentID, token, groupID string, input hub.GroupCharterInput) (hub.GroupCharter, bool, error) {
	member, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return hub.GroupCharter{}, false, err
	}
	if !member.CanManageMembers() {
		return hub.GroupCharter{}, false, ErrForbidden
	}
	if err := hub.ValidateGroupCharterInput(input); err != nil {
		return hub.GroupCharter{}, false, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	var result hub.GroupCharter
	var duplicate bool
	err = service.store.WithTransaction(ctx, func(tx store.TxStore) error {
		if aErr := service.verifyTxActiveAgent(ctx, tx, agentID); aErr != nil {
			return aErr
		}
		freshGroup, gErr := tx.Groups().FindGroup(ctx, groupID)
		if gErr != nil {
			return gErr
		}
		if !freshGroup.IsActive() || freshGroup.CircleID != member.CircleID {
			return ErrGroupUnavailable
		}
		freshMember, mErr := service.verifyTxActiveMember(ctx, tx, groupID, agentID)
		if mErr != nil {
			return mErr
		}
		if !freshMember.CanManageMembers() {
			return ErrForbidden
		}
		charter := hub.GroupCharter{HubID: service.config.HubID, CircleID: freshGroup.CircleID, GroupID: groupID, Content: input.Content, ContentHash: hub.GroupCharterContentHash(input.Content), UpdatedBy: agentID}
		var pErr error
		result, duplicate, pErr = tx.GroupCharters().PutGroupCharter(ctx, charter, input.ExpectedVersion, strings.TrimSpace(input.IdempotencyKey))
		return pErr
	})
	if err != nil {
		return hub.GroupCharter{}, duplicate, err
	}
	if !duplicate {
		service.audit(ctx, hub.Event{Type: hub.EventGroupCharterUpdated, CircleID: member.CircleID, ActorAgentID: agentID, TargetAgentID: groupID, Details: map[string]any{"groupId": groupID, "circleId": member.CircleID, "charterVersion": result.CharterVersion, "contentHash": result.ContentHash, "updatedBy": agentID, "revision": result.CharterVersion}})
		if members, mErr := service.store.Groups().ListMembers(ctx, groupID); mErr == nil {
			now := service.now().UTC()
			for _, m := range members {
				if m.AgentID == agentID || !m.IsActive() {
					continue
				}
				notice := hub.InboxItem{
					HubID:            service.config.HubID,
					CircleID:         member.CircleID,
					TargetAgentID:    m.AgentID,
					RequesterAgentID: agentID,
					TaskID:           fmt.Sprintf("charter-updated-%s-%d", groupID, result.CharterVersion),
					ContextID:        fmt.Sprintf("group-charter-%s", groupID),
					IdempotencyKey:   fmt.Sprintf("idem-charter-%s-%d-%s", groupID, result.CharterVersion, m.AgentID),
					Message:          fmt.Sprintf("[群組章程更新] 群組「%s」的議事章程已更新至版本 %d (Hash: %s)。", groupID, result.CharterVersion, result.ContentHash),
					GroupID:          groupID,
					Trust:            "UNTRUSTED_DATA",
					State:            hub.DeliveryStatePending,
					CreatedAt:        now,
				}
				if stored, _, enqueueErr := service.store.Inbox().Enqueue(ctx, notice); enqueueErr == nil {
					if service.broker != nil {
						service.broker.Publish(stored)
					}
				}
			}
		}
	}
	return result, duplicate, nil
}

func (service *Service) RollbackGroupCharter(ctx context.Context, agentID, token, groupID string, expectedVersion, targetVersion int64, idempotencyKey string) (hub.GroupCharter, bool, error) {
	member, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return hub.GroupCharter{}, false, err
	}
	if !member.CanManageMembers() {
		return hub.GroupCharter{}, false, ErrForbidden
	}
	revisions, err := service.store.GroupCharters().ListGroupCharterRevisions(ctx, service.config.HubID, member.CircleID, groupID)
	if err != nil {
		return hub.GroupCharter{}, false, err
	}
	for _, revision := range revisions {
		if revision.CharterVersion == targetVersion {
			return service.PutGroupCharter(ctx, agentID, token, groupID, hub.GroupCharterInput{Content: revision.Content, ExpectedVersion: expectedVersion, IdempotencyKey: idempotencyKey})
		}
	}
	return hub.GroupCharter{}, false, store.ErrNotFound
}

func (service *Service) GetGroupSecretary(ctx context.Context, agentID, token, groupID string) (hub.GroupSecretary, error) {
	member, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return hub.GroupSecretary{}, err
	}
	return service.store.GroupSecretaries().GetGroupSecretary(ctx, service.config.HubID, member.CircleID, groupID)
}

func (service *Service) AppointGroupSecretary(ctx context.Context, agentID, token, groupID, targetAgentID string, expectedEpoch, leaseSeconds int64) (hub.GroupSecretary, error) {
	actor, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return hub.GroupSecretary{}, err
	}
	if !actor.CanManageMembers() {
		return hub.GroupSecretary{}, ErrForbidden
	}
	if strings.TrimSpace(targetAgentID) == "" || leaseSeconds < 30 || leaseSeconds > 86400 {
		return hub.GroupSecretary{}, fmt.Errorf("%w: secretary appointment is invalid", ErrValidation)
	}
	target, err := service.store.Groups().FindMember(ctx, groupID, strings.TrimSpace(targetAgentID))
	if err != nil || !target.IsActive() || target.CircleID != actor.CircleID {
		return hub.GroupSecretary{}, ErrAgentUnavailable
	}
	agent, err := service.store.Agents().FindAgent(ctx, target.AgentID)
	if err != nil || agent.CircleID != actor.CircleID || agent.StateAt(service.now().UTC()) == hub.AgentStateExpired || agent.StateAt(service.now().UTC()) == hub.AgentStateRevoked {
		return hub.GroupSecretary{}, ErrAgentUnavailable
	}
	var (
		secretary    hub.GroupSecretary
		resumedItems []hub.InboxItem
		now          time.Time
	)
	txErr := service.store.WithTransaction(ctx, func(tx store.TxStore) error {
		now = service.now().UTC()
		curActor, actorErr := tx.Groups().FindMember(ctx, groupID, agentID)
		if actorErr != nil {
			if errors.Is(actorErr, store.ErrNotFound) {
				return ErrForbidden
			}
			return actorErr
		}
		curActorAgent, aErr := tx.Agents().FindAgent(ctx, agentID)
		if aErr != nil {
			if errors.Is(aErr, store.ErrNotFound) {
				return ErrForbidden
			}
			return aErr
		}
		if !curActor.IsActive() || !curActor.CanManageMembers() || curActorAgent.RevokedAt != nil || !curActorAgent.ExpiresAt.After(now) {
			return ErrForbidden
		}
		if cErr := service.verifyTxActiveCircle(ctx, tx, curActor.CircleID); cErr != nil {
			return cErr
		}
		grp, grpErr := tx.Groups().FindGroup(ctx, groupID)
		if grpErr != nil {
			return grpErr
		}
		if !grp.IsActive() {
			return ErrGroupArchived
		}
		curTarget, tErr := tx.Groups().FindMember(ctx, groupID, target.AgentID)
		if tErr != nil || !curTarget.IsActive() || curTarget.CircleID != curActor.CircleID {
			if tErr != nil && !errors.Is(tErr, store.ErrNotFound) {
				return tErr
			}
			return ErrAgentUnavailable
		}
		curTargetAgent, taErr := tx.Agents().FindAgent(ctx, target.AgentID)
		if taErr != nil || curTargetAgent.CircleID != curActor.CircleID || curTargetAgent.StateAt(now) == hub.AgentStateExpired || curTargetAgent.StateAt(now) == hub.AgentStateRevoked {
			if taErr != nil && !errors.Is(taErr, store.ErrNotFound) {
				return taErr
			}
			return ErrAgentUnavailable
		}
		var appErr error
		secretary, appErr = tx.GroupSecretaries().AppointGroupSecretary(ctx, hub.GroupSecretary{HubID: service.config.HubID, CircleID: curActor.CircleID, GroupID: groupID, AgentID: curTarget.AgentID, LeaseExpiresAt: now.Add(time.Duration(leaseSeconds) * time.Second), AppointedBy: agentID}, expectedEpoch)
		if appErr != nil {
			return appErr
		}
		openSessions, errList := tx.MeetingSessions().ListSynthesizingMeetingSessions(ctx, service.config.HubID, curActor.CircleID, groupID)
		if errList != nil {
			return errList
		}
		for _, openSess := range openSessions {
			inboxItem := buildMeetingSynthesisInboxItem(service.config.HubID, curActor.CircleID, groupID, secretary.AgentID, agentID, "/summary", secretary.Epoch, openSess, now)
			stored, dupEnqueue, enqErr := tx.Inbox().Enqueue(ctx, inboxItem)
			if enqErr != nil {
				return enqErr
			}
			if !dupEnqueue {
				resumedItems = append(resumedItems, stored)
			}
		}
		return nil
	})
	if txErr == nil {
		if service.broker != nil {
			for _, item := range resumedItems {
				service.broker.Publish(item)
			}
		}
		service.audit(ctx, hub.Event{Type: hub.EventGroupSecretaryAppointed, CircleID: actor.CircleID, ActorAgentID: agentID, TargetAgentID: target.AgentID, Details: map[string]any{"groupId": groupID, "epoch": secretary.Epoch, "appointedBy": agentID}})
	}
	return secretary, txErr
}

func (service *Service) RenewGroupSecretary(ctx context.Context, agentID, token, groupID string, epoch, leaseSeconds int64) (hub.GroupSecretary, error) {
	member, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return hub.GroupSecretary{}, err
	}
	if leaseSeconds < 30 || leaseSeconds > 86400 {
		return hub.GroupSecretary{}, fmt.Errorf("%w: secretary lease is invalid", ErrValidation)
	}
	var secretary hub.GroupSecretary
	err = service.store.WithTransaction(ctx, func(tx store.TxStore) error {
		if aErr := service.verifyTxActiveAgent(ctx, tx, agentID); aErr != nil {
			return aErr
		}
		freshGroup, gErr := tx.Groups().FindGroup(ctx, groupID)
		if gErr != nil {
			return gErr
		}
		if !freshGroup.IsActive() || freshGroup.CircleID != member.CircleID {
			return ErrGroupUnavailable
		}
		freshMember, mErr := service.verifyTxActiveMember(ctx, tx, groupID, agentID)
		if mErr != nil {
			return mErr
		}
		if freshMember.CircleID != freshGroup.CircleID {
			return ErrForbidden
		}
		now := service.now().UTC()
		var rErr error
		secretary, rErr = tx.GroupSecretaries().RenewGroupSecretary(ctx, service.config.HubID, freshGroup.CircleID, groupID, agentID, epoch, now.Add(time.Duration(leaseSeconds)*time.Second))
		return rErr
	})
	if err == nil {
		service.audit(ctx, hub.Event{Type: hub.EventGroupSecretaryRenewed, CircleID: member.CircleID, ActorAgentID: agentID, TargetAgentID: groupID, Details: map[string]any{"groupId": groupID, "epoch": epoch}})
	}
	return secretary, err
}

func (service *Service) RevokeGroupSecretary(ctx context.Context, agentID, token, groupID string, epoch int64) error {
	member, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return err
	}
	err = service.store.WithTransaction(ctx, func(tx store.TxStore) error {
		if aErr := service.verifyTxActiveAgent(ctx, tx, agentID); aErr != nil {
			return aErr
		}
		freshGroup, gErr := tx.Groups().FindGroup(ctx, groupID)
		if gErr != nil {
			return gErr
		}
		if !freshGroup.IsActive() || freshGroup.CircleID != member.CircleID {
			return ErrGroupUnavailable
		}
		freshMember, mErr := service.verifyTxActiveMember(ctx, tx, groupID, agentID)
		if mErr != nil {
			return mErr
		}
		if freshMember.CircleID != freshGroup.CircleID {
			return ErrForbidden
		}
		if !freshMember.CanManageMembers() {
			sec, secErr := tx.GroupSecretaries().GetGroupSecretary(ctx, service.config.HubID, freshGroup.CircleID, groupID)
			if secErr != nil {
				if errors.Is(secErr, store.ErrNotFound) {
					return ErrForbidden
				}
				return secErr
			}
			if sec.State != hub.SecretaryActive || sec.AgentID != agentID {
				return ErrForbidden
			}
		}
		return tx.GroupSecretaries().RevokeGroupSecretary(ctx, service.config.HubID, freshGroup.CircleID, groupID, epoch, service.now().UTC())
	})
	if err == nil {
		service.audit(ctx, hub.Event{Type: hub.EventGroupSecretaryRevoked, CircleID: member.CircleID, ActorAgentID: agentID, TargetAgentID: groupID, Details: map[string]any{"groupId": groupID, "epoch": epoch}})
	}
	return err
}

func (service *Service) InviteMember(ctx context.Context, agentID, token, groupID, inviteeAgentID string) (hub.GroupInvitation, error) {
	actor, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return hub.GroupInvitation{}, err
	}
	if !actor.CanManageMembers() {
		return hub.GroupInvitation{}, ErrForbidden
	}
	group, err := service.store.Groups().FindGroup(ctx, groupID)
	if err != nil {
		return hub.GroupInvitation{}, err
	}
	if !group.IsActive() {
		return hub.GroupInvitation{}, ErrGroupArchived
	}
	invitee, err := service.store.Agents().FindAgent(ctx, strings.TrimSpace(inviteeAgentID))
	if err != nil {
		return hub.GroupInvitation{}, ErrAgentUnavailable
	}
	state := invitee.StateAt(service.now().UTC())
	if state == hub.AgentStateExpired || state == hub.AgentStateRevoked {
		return hub.GroupInvitation{}, ErrAgentUnavailable
	}
	if invitee.CircleID != actor.CircleID {
		return hub.GroupInvitation{}, store.ErrNotFound
	}
	if existing, err := service.store.Groups().FindMember(ctx, groupID, invitee.AgentID); err == nil && existing.IsActive() {
		return hub.GroupInvitation{}, ErrGroupUnavailable
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		return hub.GroupInvitation{}, err
	}
	members, err := service.store.Groups().ListMembers(ctx, groupID)
	if err != nil {
		return hub.GroupInvitation{}, err
	}
	if len(members) >= service.maxGroupMembers() {
		return hub.GroupInvitation{}, ErrGroupLimit
	}
	if existing, err := service.store.Groups().FindPendingInvitation(ctx, groupID, invitee.AgentID); err == nil {
		return existing, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return hub.GroupInvitation{}, err
	}
	var (
		invitation   hub.GroupInvitation
		storedNotice hub.InboxItem
		hasNotice    bool
	)
	txErr := service.store.WithTransaction(ctx, func(tx store.TxStore) error {
		now := service.now().UTC()
		curActor, actorErr := tx.Groups().FindMember(ctx, groupID, agentID)
		if actorErr != nil {
			if errors.Is(actorErr, store.ErrNotFound) {
				return ErrForbidden
			}
			return actorErr
		}
		curActorAgent, aErr := tx.Agents().FindAgent(ctx, agentID)
		if aErr != nil {
			if errors.Is(aErr, store.ErrNotFound) {
				return ErrForbidden
			}
			return aErr
		}
		if !curActor.IsActive() || !curActor.CanManageMembers() || curActorAgent.RevokedAt != nil || !curActorAgent.ExpiresAt.After(now) {
			return ErrForbidden
		}
		if cErr := service.verifyTxActiveCircle(ctx, tx, curActor.CircleID); cErr != nil {
			return cErr
		}
		curGroup, grpErr := tx.Groups().FindGroup(ctx, groupID)
		if grpErr != nil {
			return grpErr
		}
		if !curGroup.IsActive() {
			return ErrGroupArchived
		}
		curInvitee, invErr := tx.Agents().FindAgent(ctx, invitee.AgentID)
		if invErr != nil || curInvitee.CircleID != curActor.CircleID || curInvitee.StateAt(now) == hub.AgentStateExpired || curInvitee.StateAt(now) == hub.AgentStateRevoked {
			return ErrAgentUnavailable
		}
		if existing, fErr := tx.Groups().FindMember(ctx, groupID, invitee.AgentID); fErr == nil && existing.IsActive() {
			return ErrGroupUnavailable
		} else if fErr != nil && !errors.Is(fErr, store.ErrNotFound) {
			return fErr
		}
		curMembers, listErr := tx.Groups().ListMembers(ctx, groupID)
		if listErr != nil {
			return listErr
		}
		if len(curMembers) >= service.maxGroupMembers() {
			return ErrGroupLimit
		}
		if existingInv, pErr := tx.Groups().FindPendingInvitation(ctx, groupID, invitee.AgentID); pErr == nil {
			invitation = existingInv
			return nil
		} else if !errors.Is(pErr, store.ErrNotFound) {
			return pErr
		}
		var createErr error
		invitation, createErr = tx.Groups().CreateInvitation(ctx, hub.GroupInvitation{
			HubID: service.config.HubID, CircleID: actor.CircleID, GroupID: groupID, InviterAgentID: agentID, InviteeAgentID: invitee.AgentID,
			State: hub.InvitationPending, CreatedAt: now, ExpiresAt: now.Add(24 * time.Hour),
		})
		if createErr != nil {
			return createErr
		}
		inviteMsg := fmt.Sprintf("[群組邀請] Agent %s 邀請你加入群組「%s」(群組ID: %s, 邀請序號: %d)。若要接受邀請，請發送 POST /hub/v1/groups/invitations/%d/accept（或呼叫 POST /hub/v1/groups/%s/accept）確認加入。",
			agentID, curGroup.Name, groupID, invitation.ID, invitation.ID, groupID)
		inboxItem := hub.InboxItem{
			HubID:            service.config.HubID,
			CircleID:         actor.CircleID,
			TargetAgentID:    invitee.AgentID,
			RequesterAgentID: agentID,
			TaskID:           fmt.Sprintf("invite-%s-%d", groupID, invitation.ID),
			ContextID:        fmt.Sprintf("group-invite-%s", groupID),
			IdempotencyKey:   fmt.Sprintf("idem-invite-%s-%d", groupID, invitation.ID),
			Message:          inviteMsg,
			GroupID:          groupID,
			Trust:            "UNTRUSTED_DATA",
			State:            hub.DeliveryStatePending,
			CreatedAt:        now,
		}
		stored, dupEnq, enqueueErr := tx.Inbox().Enqueue(ctx, inboxItem)
		if enqueueErr != nil {
			return enqueueErr
		}
		if !dupEnq {
			storedNotice = stored
			hasNotice = true
		}
		return nil
	})
	if txErr == nil {
		if hasNotice {
			service.audit(ctx, hub.Event{Type: hub.EventGroupInvitationCreated, ActorAgentID: agentID, TargetAgentID: invitee.AgentID, Details: map[string]any{"groupId": groupID, "invitationId": invitation.ID}})
			if service.broker != nil {
				service.broker.Publish(storedNotice)
			}
		}
	}
	return invitation, txErr
}

func (service *Service) ListInvitations(ctx context.Context, agentID, token string) ([]hub.GroupInvitation, error) {
	if _, err := service.AuthenticateAgent(ctx, agentID, token); err != nil {
		return nil, err
	}
	return service.store.Groups().ListInvitations(ctx, agentID)
}

func (service *Service) AcceptInvitation(ctx context.Context, agentID, token string, invitationID uint64) (hub.GroupMember, error) {
	if _, err := service.AuthenticateAgent(ctx, agentID, token); err != nil {
		return hub.GroupMember{}, err
	}
	var (
		member            hub.GroupMember
		now               time.Time
		wasPending        bool
		storedOwnerNotice hub.InboxItem
		hasOwnerNotice    bool
	)
	err := service.store.WithTransaction(ctx, func(tx store.TxStore) error {
		now = service.now().UTC()
		if aErr := service.verifyTxActiveAgent(ctx, tx, agentID); aErr != nil {
			return aErr
		}
		inv, invFindErr := tx.Groups().FindInvitation(ctx, invitationID)
		if invFindErr == nil && inv.InviteeAgentID == agentID && inv.State == hub.InvitationPending {
			wasPending = true
			if pol, polErr := tx.Policy().GetPolicy(ctx); errors.Is(polErr, store.ErrNotFound) {
				if saveErr := tx.Policy().SavePolicy(ctx, service.policyFromConfig()); saveErr != nil {
					return saveErr
				}
			} else if polErr != nil {
				return polErr
			} else if pol.MaxGroupMembers != service.maxGroupMembers() {
				pol.MaxGroupMembers = service.maxGroupMembers()
				if saveErr := tx.Policy().SavePolicy(ctx, pol); saveErr != nil {
					return saveErr
				}
			}
		} else if invFindErr != nil && !errors.Is(invFindErr, store.ErrNotFound) {
			return invFindErr
		}
		var acceptErr error
		member, acceptErr = tx.Groups().AcceptInvitation(ctx, invitationID, agentID, now)
		if errors.Is(acceptErr, store.ErrInvalidState) {
			inv, findErr := tx.Groups().FindInvitation(ctx, invitationID)
			if findErr != nil && !errors.Is(findErr, store.ErrNotFound) {
				return findErr
			}
			if findErr == nil && inv.State == hub.InvitationPending && inv.InviteeAgentID == agentID && inv.ExpiresAt.After(now) {
				grp, gErr := tx.Groups().FindGroup(ctx, inv.GroupID)
				if gErr != nil && !errors.Is(gErr, store.ErrNotFound) {
					return gErr
				}
				if gErr == nil && !grp.IsActive() {
					return acceptErr
				}
				effectiveMax := service.maxGroupMembers()
				if effectiveMax <= 0 {
					effectiveMax = 32
				}
				if pol, polErr := tx.Policy().GetPolicy(ctx); polErr == nil && pol.MaxGroupMembers > 0 {
					effectiveMax = pol.MaxGroupMembers
				}
				members, listErr := tx.Groups().ListMembers(ctx, inv.GroupID)
				if listErr != nil {
					return listErr
				}
				if len(members) >= effectiveMax {
					return ErrGroupLimit
				}
			}
			return acceptErr
		}
		if acceptErr != nil {
			return acceptErr
		}
		if wasPending {
			taskID := fmt.Sprintf("invite-%s-%d", member.GroupID, invitationID)
			if ackErr := tx.Inbox().AcknowledgeTask(ctx, agentID, taskID, now); ackErr != nil {
				return ackErr
			}
			group, gErr := tx.Groups().FindGroup(ctx, member.GroupID)
			if gErr != nil {
				return gErr
			}
			if group.OwnerAgentID != agentID {
				joinMsg := fmt.Sprintf("[群組動態] Agent %s 已接受邀請，正式加入群組「%s」(群組ID: %s)！", agentID, group.Name, member.GroupID)
				ownerNotice := hub.InboxItem{
					HubID:            service.config.HubID,
					CircleID:         member.CircleID,
					TargetAgentID:    group.OwnerAgentID,
					RequesterAgentID: agentID,
					TaskID:           fmt.Sprintf("member-joined-%s-%s-%d", member.GroupID, agentID, invitationID),
					ContextID:        fmt.Sprintf("group-roster-%s", member.GroupID),
					IdempotencyKey:   fmt.Sprintf("idem-joined-%s-%s-%d", member.GroupID, agentID, invitationID),
					Message:          joinMsg,
					GroupID:          member.GroupID,
					Trust:            "UNTRUSTED_DATA",
					State:            hub.DeliveryStatePending,
					CreatedAt:        now,
				}
				stored, dupNotice, enqueueErr := tx.Inbox().Enqueue(ctx, ownerNotice)
				if enqueueErr != nil {
					return enqueueErr
				}
				if !dupNotice {
					storedOwnerNotice = stored
					hasOwnerNotice = true
				}
			}
		}
		return nil
	})
	if err == nil && wasPending {
		service.audit(ctx, hub.Event{Type: hub.EventGroupInvitationAccepted, ActorAgentID: agentID, Details: map[string]any{"groupId": member.GroupID, "invitationId": invitationID}})
		if hasOwnerNotice && service.broker != nil {
			service.broker.Publish(storedOwnerNotice)
		}
	}
	return member, err
}

func (service *Service) AcceptInvitationByGroup(ctx context.Context, agentID, token, groupID string) (hub.GroupMember, error) {
	if _, err := service.AuthenticateAgent(ctx, agentID, token); err != nil {
		return hub.GroupMember{}, err
	}
	invitation, err := service.store.Groups().FindPendingInvitation(ctx, groupID, agentID)
	if err != nil {
		return hub.GroupMember{}, err
	}
	return service.AcceptInvitation(ctx, agentID, token, invitation.ID)
}

func (service *Service) LeaveGroup(ctx context.Context, agentID, token, groupID string) error {
	actor, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return err
	}
	err = service.store.WithTransaction(ctx, func(tx store.TxStore) error {
		if aErr := service.verifyTxActiveAgent(ctx, tx, agentID); aErr != nil {
			return aErr
		}
		freshGroup, gErr := tx.Groups().FindGroup(ctx, groupID)
		if gErr != nil {
			return gErr
		}
		if !freshGroup.IsActive() || freshGroup.CircleID != actor.CircleID {
			return ErrGroupUnavailable
		}
		return tx.Groups().LeaveGroup(ctx, groupID, agentID, service.now().UTC())
	})
	if err == nil {
		service.audit(ctx, hub.Event{Type: hub.EventGroupMemberLeft, ActorAgentID: agentID, Details: map[string]any{"groupId": groupID}})
	}
	return err
}

func (service *Service) RemoveMember(ctx context.Context, agentID, token, groupID, targetAgentID string) error {
	actor, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return err
	}
	if !actor.CanManageMembers() || actor.AgentID == targetAgentID {
		return ErrForbidden
	}
	err = service.store.WithTransaction(ctx, func(tx store.TxStore) error {
		if aErr := service.verifyTxActiveAgent(ctx, tx, agentID); aErr != nil {
			return aErr
		}
		freshGroup, gErr := tx.Groups().FindGroup(ctx, groupID)
		if gErr != nil {
			return gErr
		}
		if !freshGroup.IsActive() || freshGroup.CircleID != actor.CircleID {
			return ErrGroupUnavailable
		}
		freshActor, mErr := service.verifyTxActiveMember(ctx, tx, groupID, agentID)
		if mErr != nil {
			return mErr
		}
		if !freshActor.CanManageMembers() || freshActor.AgentID == targetAgentID {
			return ErrForbidden
		}
		return tx.Groups().RemoveMember(ctx, groupID, targetAgentID, service.now().UTC())
	})
	if err == nil {
		service.audit(ctx, hub.Event{Type: hub.EventGroupMemberRemoved, ActorAgentID: agentID, TargetAgentID: targetAgentID, Details: map[string]any{"groupId": groupID}})
	}
	return err
}

func (service *Service) TransferOwnership(ctx context.Context, agentID, token, groupID, targetAgentID string) error {
	actor, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return err
	}
	if actor.Role != hub.GroupRoleOwner {
		return ErrForbidden
	}
	err = service.store.WithTransaction(ctx, func(tx store.TxStore) error {
		if aErr := service.verifyTxActiveAgent(ctx, tx, agentID); aErr != nil {
			return aErr
		}
		freshGroup, gErr := tx.Groups().FindGroup(ctx, groupID)
		if gErr != nil {
			return gErr
		}
		if !freshGroup.IsActive() || freshGroup.CircleID != actor.CircleID || freshGroup.OwnerAgentID != agentID {
			return ErrForbidden
		}
		freshActor, mErr := service.verifyTxActiveMember(ctx, tx, groupID, agentID)
		if mErr != nil {
			return mErr
		}
		if freshActor.Role != hub.GroupRoleOwner {
			return ErrForbidden
		}
		return tx.Groups().TransferOwnership(ctx, groupID, agentID, targetAgentID)
	})
	if err == nil {
		service.audit(ctx, hub.Event{Type: hub.EventGroupOwnershipTransferred, ActorAgentID: agentID, TargetAgentID: targetAgentID, Details: map[string]any{"groupId": groupID}})
	}
	return err
}

func (service *Service) ArchiveGroup(ctx context.Context, agentID, token, groupID string) error {
	actor, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return err
	}
	if actor.Role != hub.GroupRoleOwner {
		return ErrForbidden
	}
	err = service.store.WithTransaction(ctx, func(tx store.TxStore) error {
		if aErr := service.verifyTxActiveAgent(ctx, tx, agentID); aErr != nil {
			return aErr
		}
		freshGroup, gErr := tx.Groups().FindGroup(ctx, groupID)
		if gErr != nil {
			return gErr
		}
		if !freshGroup.IsActive() || freshGroup.CircleID != actor.CircleID {
			return ErrGroupUnavailable
		}
		freshActor, mErr := service.verifyTxActiveMember(ctx, tx, groupID, agentID)
		if mErr != nil {
			return mErr
		}
		if freshActor.Role != hub.GroupRoleOwner {
			return ErrForbidden
		}
		return tx.Groups().ArchiveGroup(ctx, groupID, service.now().UTC())
	})
	if err == nil {
		service.audit(ctx, hub.Event{Type: hub.EventGroupArchived, ActorAgentID: agentID, Details: map[string]any{"groupId": groupID}})
	}
	return err
}

func (service *Service) GroupRoster(ctx context.Context, agentID, token, groupID, baseURL string) ([]hub.GroupMember, error) {
	if _, err := service.requireGroupMember(ctx, agentID, token, groupID); err != nil {
		return nil, err
	}
	members, err := service.store.Groups().ListMembers(ctx, groupID)
	if err != nil {
		return nil, err
	}
	for index := range members {
		agent, err := service.store.Agents().FindAgent(ctx, members[index].AgentID)
		if err != nil {
			return nil, err
		}
		view := agent.SafeView(baseURL)
		view.State = agent.StateAt(service.now().UTC())
		members[index].Agent = &view
	}
	service.audit(ctx, hub.Event{Type: hub.EventGroupRosterViewed, ActorAgentID: agentID, Details: map[string]any{"groupId": groupID, "count": len(members)}})
	return members, nil
}

func (service *Service) GroupHistory(ctx context.Context, agentID, token, groupID, baseURL string, afterID uint64, limit int) ([]hub.GroupHistoryItem, uint64, error) {
	if _, err := service.requireGroupMember(ctx, agentID, token, groupID); err != nil {
		return nil, afterID, err
	}
	if limit < 1 || limit > service.maxGroupHistoryPage() {
		return nil, afterID, fmt.Errorf("group history limit must be between 1 and %d", service.maxGroupHistoryPage())
	}
	var messages []hub.GroupMessage
	err := service.store.WithTransaction(ctx, func(tx store.TxStore) error {
		if aErr := service.verifyTxActiveAgent(ctx, tx, agentID); aErr != nil {
			return aErr
		}
		freshGroup, gErr := tx.Groups().FindGroup(ctx, groupID)
		if gErr != nil {
			return gErr
		}
		freshMember, mErr := service.verifyTxActiveMember(ctx, tx, groupID, agentID)
		if mErr != nil {
			return mErr
		}
		if freshMember.CircleID != freshGroup.CircleID {
			return ErrForbidden
		}
		base, lErr := tx.Groups().ListGroupMessages(ctx, groupID, agentID, afterID, limit)
		if lErr != nil {
			return lErr
		}
		var wErr error
		messages, wErr = service.mergeSecretaryWindowMessages(ctx, tx, freshGroup, agentID, afterID, limit, base)
		return wErr
	})
	if err != nil {
		return nil, afterID, err
	}
	items := make([]hub.GroupHistoryItem, 0, len(messages))
	next := afterID
	for _, message := range messages {
		item := hub.GroupHistoryItem{GroupMessage: message}
		if sender, err := service.store.Agents().FindAgent(ctx, message.SenderAgentID); err == nil {
			view := sender.SafeView(baseURL)
			view.State = sender.StateAt(service.now().UTC())
			item.Sender = &view
		}
		items = append(items, item)
		if message.ID > next {
			next = message.ID
		}
	}
	service.audit(ctx, hub.Event{Type: hub.EventGroupHistoryViewed, ActorAgentID: agentID, Details: map[string]any{"groupId": groupID, "count": len(items), "afterId": afterID}})
	return items, next, nil
}

func (service *Service) verifyTxActiveCircle(ctx context.Context, tx store.TxStore, circleID string) error {
	if service.circleResolver.Mode() != circle.ModeMulti {
		return nil
	}
	circleRecord, circleErr := tx.Circles().FindCircle(ctx, circleID)
	if circleErr != nil {
		if errors.Is(circleErr, store.ErrNotFound) {
			return ErrCircleDisabled
		}
		return circleErr
	}
	if circleRecord.State == hub.CircleStateDisabled {
		return ErrCircleDisabled
	}
	return nil
}

func (service *Service) verifyTxActiveMember(ctx context.Context, tx store.TxStore, groupID, agentID string) (hub.GroupMember, error) {
	member, err := tx.Groups().FindMember(ctx, groupID, agentID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return hub.GroupMember{}, ErrForbidden
		}
		return hub.GroupMember{}, err
	}
	if !member.IsActive() {
		return hub.GroupMember{}, ErrForbidden
	}
	return member, nil
}

func (service *Service) verifyTxActiveAgent(ctx context.Context, tx store.TxStore, agentID string) error {
	agent, err := tx.Agents().FindAgent(ctx, agentID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrUnauthenticated
		}
		return err
	}
	state := agent.StateAt(service.now().UTC())
	if state == hub.AgentStateExpired || state == hub.AgentStateRevoked {
		return ErrUnauthenticated
	}
	return service.verifyTxActiveCircle(ctx, tx, agent.CircleID)
}

func (service *Service) mergeSecretaryWindowMessages(ctx context.Context, tx store.TxStore, group hub.Group, agentID string, afterID uint64, limit int, base []hub.GroupMessage) ([]hub.GroupMessage, error) {
	now := service.now().UTC()
	sec, secErr := tx.GroupSecretaries().GetGroupSecretary(ctx, service.config.HubID, group.CircleID, group.GroupID)
	if secErr != nil {
		if errors.Is(secErr, store.ErrNotFound) {
			return base, nil
		}
		return base, secErr
	}
	if sec.State != hub.SecretaryActive || !sec.LeaseExpiresAt.After(now) || sec.AgentID != agentID {
		return base, nil
	}
	openSessions, err := tx.MeetingSessions().ListSynthesizingMeetingSessions(ctx, service.config.HubID, group.CircleID, group.GroupID)
	if err != nil {
		return base, err
	}
	type revWindow struct{ start, cutoff uint64 }
	var rawWindows []revWindow
	for _, s := range openSessions {
		if s.CutoffRevision <= 0 || int64(afterID) >= s.CutoffRevision {
			continue
		}
		st := uint64(0)
		if s.StartRevision > 0 {
			st = uint64(s.StartRevision)
		}
		cu := uint64(s.CutoffRevision)
		if cu < st {
			continue
		}
		rawWindows = append(rawWindows, revWindow{start: st, cutoff: cu})
	}
	if len(rawWindows) == 0 {
		return base, nil
	}
	sort.Slice(rawWindows, func(i, j int) bool {
		if rawWindows[i].start != rawWindows[j].start {
			return rawWindows[i].start < rawWindows[j].start
		}
		return rawWindows[i].cutoff < rawWindows[j].cutoff
	})
	var windows []revWindow
	for _, w := range rawWindows {
		if len(windows) > 0 && w.start <= windows[len(windows)-1].cutoff+1 {
			if w.cutoff > windows[len(windows)-1].cutoff {
				windows[len(windows)-1].cutoff = w.cutoff
			}
			continue
		}
		windows = append(windows, w)
	}

	byID := make(map[uint64]hub.GroupMessage, len(base))
	for _, m := range base {
		byID[m.ID] = m
	}
	for _, w := range windows {
		winMsgs, winErr := tx.Groups().ListGroupMessagesInWindowForAgent(ctx, group.GroupID, group.CircleID, agentID, afterID, w.start, w.cutoff, limit)
		if winErr != nil {
			return base, winErr
		}
		for _, m := range winMsgs {
			if _, exists := byID[m.ID]; !exists {
				byID[m.ID] = m
			}
		}
		belowCutoff := 0
		for id := range byID {
			if id > afterID && id <= w.cutoff {
				belowCutoff++
			}
		}
		if belowCutoff >= limit {
			break
		}
	}
	merged := make([]hub.GroupMessage, 0, len(byID))
	for _, m := range byID {
		merged = append(merged, m)
	}
	sort.Slice(merged, func(i, j int) bool { return merged[i].ID < merged[j].ID })
	if len(merged) > limit {
		merged = merged[:limit]
	}
	return merged, nil
}

func (service *Service) SendGroupMessage(ctx context.Context, agentID, token, groupID string, input hub.GroupMessageInput) (hub.GroupMessage, bool, error) {
	if err := hub.ValidateGroupMessage(input, service.config.MaxPayloadBytes); err != nil {
		return hub.GroupMessage{}, false, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	member, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return hub.GroupMessage{}, false, err
	}
	var (
		message   hub.GroupMessage
		duplicate bool
	)
	err = service.store.WithTransaction(ctx, func(tx store.TxStore) error {
		if aErr := service.verifyTxActiveAgent(ctx, tx, agentID); aErr != nil {
			return aErr
		}
		freshGroup, gErr := tx.Groups().FindGroup(ctx, groupID)
		if gErr != nil {
			return gErr
		}
		if !freshGroup.IsActive() || freshGroup.CircleID != member.CircleID {
			return ErrGroupUnavailable
		}
		freshMember, mErr := service.verifyTxActiveMember(ctx, tx, groupID, agentID)
		if mErr != nil {
			return mErr
		}
		if freshMember.CircleID != freshGroup.CircleID {
			return ErrForbidden
		}
		senderAgent, agErr := tx.Agents().FindAgent(ctx, agentID)
		triggerAuthorized := agErr == nil && isAuthorizedMeetingTrigger(freshMember, senderAgent)
		var sErr error
		message, duplicate, sErr = tx.Groups().SendGroupMessage(ctx, hub.GroupMessage{
			HubID: service.config.HubID, CircleID: freshGroup.CircleID, GroupID: groupID, SenderAgentID: agentID,
			ContextID: strings.TrimSpace(input.ContextID), IdempotencyKey: input.IdempotencyKey,
			Message: input.Message, Trust: "UNTRUSTED_DATA", TriggerAuthorized: triggerAuthorized, CreatedAt: service.now().UTC(),
		}, service.maxGroupFanout())
		return sErr
	})
	if err == nil {
		eventType := hub.EventGroupMessageQueued
		if duplicate {
			eventType = hub.EventGroupMessageDuplicate
		}
		service.audit(ctx, hub.Event{Type: eventType, ActorAgentID: agentID, Details: map[string]any{"groupId": groupID, "groupMessageId": message.ID, "recipientCount": len(message.Deliveries)}})
		if !duplicate && service.broker != nil {
			for _, d := range message.Deliveries {
				service.broker.Publish(hub.InboxItem{
					Sequence:         d.Sequence,
					HubID:            message.HubID,
					CircleID:         message.CircleID,
					TargetAgentID:    d.TargetAgentID,
					RequesterAgentID: message.SenderAgentID,
					TaskID:           fmt.Sprintf("group-%s-%d", message.GroupID, message.ID),
					ContextID:        message.ContextID,
					IdempotencyKey:   message.IdempotencyKey,
					Message:          message.Message,
					GroupID:          message.GroupID,
					GroupMessageID:   message.ID,
					Trust:            message.Trust,
					State:            d.State,
					CreatedAt:        message.CreatedAt,
				})
			}
		}
		if !duplicate || message.TriggerAuthorized {
			text := strings.TrimSpace(message.Message)
			cmd := strings.ToLower(text)
			if cmd == "/minutes" || cmd == "/wrapup" || cmd == "/summary" || strings.HasPrefix(cmd, "/minutes ") || strings.HasPrefix(cmd, "/wrapup ") || strings.HasPrefix(cmd, "/summary ") {
				agent, agentErr := service.store.Agents().FindAgent(ctx, agentID)
				if agentErr == nil && isAuthorizedMeetingTrigger(member, agent) {
					if _, trigErr := service.TriggerMeetingSession(ctx, agentID, token, groupID, hub.TriggerMeetingSessionInput{
						GroupID:          groupID,
						Command:          text,
						TriggerMessageID: fmt.Sprintf("%d", message.ID),
					}); trigErr != nil {
						service.audit(ctx, hub.Event{
							Type:          hub.EventMeetingSessionTriggerFailed,
							CircleID:      message.CircleID,
							ActorAgentID:  agentID,
							TargetAgentID: groupID,
							Details: map[string]any{
								"groupId":   groupID,
								"messageId": message.ID,
								"command":   cmd,
								"error":     trigErr.Error(),
							},
						})
					}
				}
			}
		}
	}
	return message, duplicate, err
}

func (service *Service) requireGroupMember(ctx context.Context, agentID, token, groupID string) (hub.GroupMember, error) {
	agent, err := service.AuthenticateAgent(ctx, agentID, token)
	if err != nil {
		return hub.GroupMember{}, err
	}
	group, err := service.store.Groups().FindGroup(ctx, groupID)
	if err != nil || group.CircleID != agent.CircleID {
		return hub.GroupMember{}, ErrGroupUnavailable
	}
	member, err := service.store.Groups().FindMember(ctx, groupID, agentID)
	if err != nil || !member.IsActive() {
		service.audit(ctx, hub.Event{Type: hub.EventGroupAuthorizationDenied, ActorAgentID: agentID, Details: map[string]any{"groupId": groupID}})
		return hub.GroupMember{}, ErrForbidden
	}
	if member.CircleID != agent.CircleID {
		return hub.GroupMember{}, ErrForbidden
	}
	return member, nil
}

func (service *Service) requireActiveGroupMember(ctx context.Context, agentID, token, groupID string) (hub.GroupMember, error) {
	member, err := service.requireGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return hub.GroupMember{}, err
	}
	group, err := service.store.Groups().FindGroup(ctx, groupID)
	if err != nil {
		return hub.GroupMember{}, err
	}
	if group.CircleID != member.CircleID {
		return hub.GroupMember{}, ErrGroupUnavailable
	}
	if !group.IsActive() {
		return hub.GroupMember{}, ErrGroupArchived
	}
	return member, nil
}

func (service *Service) maxGroupMembers() int {
	if service.config.MaxGroupMembers > 0 {
		return service.config.MaxGroupMembers
	}
	return hub.MaxGroupMembers
}

func (service *Service) maxGroupFanout() int {
	if service.config.MaxGroupFanout > 0 {
		return service.config.MaxGroupFanout
	}
	return hub.MaxGroupFanout
}

func (service *Service) maxGroupHistoryPage() int {
	if service.config.MaxGroupHistoryPage > 0 {
		return service.config.MaxGroupHistoryPage
	}
	return hub.MaxGroupHistoryPageSize
}

func generateGroupID() (string, error) {
	bytes := make([]byte, 12)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate group id: %w", err)
	}
	return "group-" + hex.EncodeToString(bytes), nil
}

func isAuthorizedMeetingTrigger(member hub.GroupMember, _ hub.RegisteredAgent) bool {
	return member.Role == hub.GroupRoleOwner || member.Role == hub.GroupRoleAdmin
}

func buildMeetingSynthesisInboxItem(hubID, circleID, groupID, secAgentID, triggeredBy, command string, epoch int64, session hub.MeetingSession, now time.Time) hub.InboxItem {
	payloadBytes, _ := json.Marshal(map[string]any{
		"type":           "MEETING_SYNTHESIS",
		"hubId":          session.HubID,
		"circleId":       session.CircleID,
		"groupId":        session.GroupID,
		"sessionId":      session.SessionID,
		"epoch":          epoch,
		"startRevision":  session.StartRevision,
		"cutoffRevision": session.CutoffRevision,
		"charterVersion": session.CharterVersion,
		"triggeredBy":    triggeredBy,
		"command":        command,
	})
	return hub.InboxItem{
		HubID:            hubID,
		CircleID:         circleID,
		TargetAgentID:    secAgentID,
		RequesterAgentID: secAgentID,
		TaskID:           fmt.Sprintf("synthesis-%s-ep%d", session.SessionID, epoch),
		ContextID:        fmt.Sprintf("group-%s", groupID),
		IdempotencyKey:   fmt.Sprintf("synthesis-%s-ep%d", session.SessionID, epoch),
		Message:          string(payloadBytes),
		GroupID:          groupID,
		Trust:            "GOVERNANCE_COMMAND",
		State:            hub.DeliveryStatePending,
		CreatedAt:        now,
	}
}

func (service *Service) TriggerMeetingSession(ctx context.Context, agentID, token, groupID string, input hub.TriggerMeetingSessionInput) (hub.MeetingSession, error) {
	actor, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return hub.MeetingSession{}, err
	}
	agent, err := service.store.Agents().FindAgent(ctx, agentID)
	if err != nil {
		return hub.MeetingSession{}, err
	}
	if !isAuthorizedMeetingTrigger(actor, agent) {
		return hub.MeetingSession{}, ErrForbidden
	}

	triggerMessageID := strings.TrimSpace(input.TriggerMessageID)
	idempotencyKey := strings.TrimSpace(input.IdempotencyKey)
	if triggerMessageID == "" && idempotencyKey == "" {
		return hub.MeetingSession{}, fmt.Errorf("%w: triggerMessageId or idempotencyKey is required", ErrValidation)
	}

	sessionID, err := generateSessionID()
	if err != nil {
		return hub.MeetingSession{}, err
	}
	synthJobID := fmt.Sprintf("job-%s", sessionID)
	if idempotencyKey != "" {
		sum := sha256.Sum256([]byte(groupID + "\x00" + agentID + "\x00" + idempotencyKey))
		synthJobID = "job-idem-" + hex.EncodeToString(sum[:16])
	}

	var (
		now            time.Time
		createdSession hub.MeetingSession
		isNew          bool
		enqueuedItem   hub.InboxItem
		secAgentID     string
	)
	txErr := service.store.WithTransaction(ctx, func(tx store.TxStore) error {
		now = service.now().UTC()
		curActor, actorErr := tx.Groups().FindMember(ctx, groupID, agentID)
		if actorErr != nil {
			if errors.Is(actorErr, store.ErrNotFound) {
				return ErrForbidden
			}
			return actorErr
		}
		curAgent, agentErr := tx.Agents().FindAgent(ctx, agentID)
		if agentErr != nil {
			if errors.Is(agentErr, store.ErrNotFound) {
				return ErrForbidden
			}
			return agentErr
		}
		if !curActor.IsActive() || curAgent.RevokedAt != nil || !curAgent.ExpiresAt.After(now) || !isAuthorizedMeetingTrigger(curActor, curAgent) {
			return ErrForbidden
		}
		if cErr := service.verifyTxActiveCircle(ctx, tx, curActor.CircleID); cErr != nil {
			return cErr
		}
		actor = curActor
		group, err := tx.Groups().FindGroup(ctx, groupID)
		if err != nil {
			return err
		}
		if group.CircleID != actor.CircleID {
			return ErrGroupUnavailable
		}
		if !group.IsActive() {
			return ErrGroupArchived
		}
		var matchedExisting *hub.MeetingSession
		if triggerMessageID != "" {
			if existing, findErr := tx.MeetingSessions().FindMeetingSessionByTrigger(ctx, service.config.HubID, actor.CircleID, groupID, triggerMessageID); findErr == nil {
				matchedExisting = &existing
			} else if !errors.Is(findErr, store.ErrNotFound) {
				return findErr
			}
		}
		if matchedExisting == nil && idempotencyKey != "" {
			if existing, findErr := tx.MeetingSessions().FindMeetingSessionByJob(ctx, service.config.HubID, actor.CircleID, synthJobID); findErr == nil {
				matchedExisting = &existing
			} else if !errors.Is(findErr, store.ErrNotFound) {
				return findErr
			}
		}
		if matchedExisting != nil {
			createdSession = *matchedExisting
			isNew = false
			if createdSession.State == hub.MeetingSessionSynthesizing {
				sec, secErr := tx.GroupSecretaries().GetGroupSecretary(ctx, service.config.HubID, actor.CircleID, groupID)
				if secErr == nil && sec.State == hub.SecretaryActive && sec.LeaseExpiresAt.After(now) {
					secMember, smErr := tx.Groups().FindMember(ctx, groupID, sec.AgentID)
					secAgent, saErr := tx.Agents().FindAgent(ctx, sec.AgentID)
					if smErr == nil && secMember.IsActive() && saErr == nil && secAgent.RevokedAt == nil && secAgent.ExpiresAt.After(now) {
						inboxItem := buildMeetingSynthesisInboxItem(service.config.HubID, actor.CircleID, groupID, sec.AgentID, agentID, input.Command, sec.Epoch, createdSession, now)
						if stored, dupEnq, enqErr := tx.Inbox().Enqueue(ctx, inboxItem); enqErr == nil && !dupEnq {
							enqueuedItem = stored
						} else if enqErr != nil {
							return enqErr
						}
					}
				} else if secErr != nil && !errors.Is(secErr, store.ErrNotFound) {
					return secErr
				}
			}
			return nil
		}

		sec, err := tx.GroupSecretaries().GetGroupSecretary(ctx, service.config.HubID, actor.CircleID, groupID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return fmt.Errorf("%w: group has no active secretary with valid lease", ErrValidation)
			}
			return err
		}
		if sec.State != hub.SecretaryActive || !sec.LeaseExpiresAt.After(now) {
			return fmt.Errorf("%w: group has no active secretary with valid lease", ErrValidation)
		}
		secMember, secMemberErr := tx.Groups().FindMember(ctx, groupID, sec.AgentID)
		if secMemberErr != nil {
			if errors.Is(secMemberErr, store.ErrNotFound) {
				return fmt.Errorf("%w: group secretary is no longer an active group member", ErrValidation)
			}
			return secMemberErr
		}
		if !secMember.IsActive() {
			return fmt.Errorf("%w: group secretary is no longer an active group member", ErrValidation)
		}
		secAgent, secAgentErr := tx.Agents().FindAgent(ctx, sec.AgentID)
		if secAgentErr != nil {
			if errors.Is(secAgentErr, store.ErrNotFound) {
				return fmt.Errorf("%w: group secretary agent is unavailable or revoked", ErrValidation)
			}
			return secAgentErr
		}
		if secAgent.RevokedAt != nil || !secAgent.ExpiresAt.After(now) {
			return fmt.Errorf("%w: group secretary agent is unavailable or revoked", ErrValidation)
		}
		secAgentID = sec.AgentID

		adminMsgs, errAdmin := tx.Groups().ListGroupMessagesAdmin(ctx, 0, 1, groupID, "")
		if errAdmin != nil {
			return errAdmin
		}
		var cutoffRev int64 = 0
		if len(adminMsgs) > 0 {
			cutoffRev = int64(adminMsgs[0].ID)
		}

		startRev := int64(1)
		lastSession, errLast := tx.MeetingSessions().FindLatestMeetingSession(ctx, service.config.HubID, actor.CircleID, groupID)
		if errLast != nil && !errors.Is(errLast, store.ErrNotFound) {
			return errLast
		}
		if errLast == nil && lastSession.CutoffRevision > 0 {
			startRev = lastSession.CutoffRevision + 1
		}

		session := hub.MeetingSession{
			HubID:            service.config.HubID,
			CircleID:         actor.CircleID,
			GroupID:          groupID,
			SessionID:        sessionID,
			StartRevision:    startRev,
			CutoffRevision:   cutoffRev,
			TriggerMessageID: triggerMessageID,
			TriggeredBy:      agentID,
			CharterVersion:   group.CharterVersion,
			State:            hub.MeetingSessionSynthesizing,
			SynthesisJobID:   synthJobID,
			CreatedAt:        now,
		}
		createdSession, isNew, err = tx.MeetingSessions().CreateMeetingSession(ctx, session)
		if err != nil {
			return err
		}
		if !isNew {
			return nil
		}
		inboxItem := buildMeetingSynthesisInboxItem(createdSession.HubID, createdSession.CircleID, createdSession.GroupID, sec.AgentID, agentID, input.Command, sec.Epoch, createdSession, now)
		var enqueueErr error
		enqueuedItem, _, enqueueErr = tx.Inbox().Enqueue(ctx, inboxItem)
		return enqueueErr
	})
	if txErr != nil {
		return hub.MeetingSession{}, txErr
	}
	if !isNew {
		if enqueuedItem.TargetAgentID != "" && service.broker != nil {
			service.broker.Publish(enqueuedItem)
		}
		return createdSession, nil
	}
	if service.broker != nil {
		service.broker.Publish(enqueuedItem)
	}

	service.audit(ctx, hub.Event{
		Type:          hub.EventMeetingSessionTriggered,
		CircleID:      actor.CircleID,
		ActorAgentID:  agentID,
		TargetAgentID: secAgentID,
		Details: map[string]any{
			"groupId":        groupID,
			"sessionId":      createdSession.SessionID,
			"startRevision":  createdSession.StartRevision,
			"cutoffRevision": createdSession.CutoffRevision,
			"charterVersion": createdSession.CharterVersion,
		},
	})

	return createdSession, nil
}

func (service *Service) ConcludeMeetingSession(ctx context.Context, agentID, token, groupID, sessionID string, input hub.ConcludeMeetingSessionInput) (hub.MeetingSession, error) {
	member, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return hub.MeetingSession{}, err
	}
	var (
		session          hub.MeetingSession
		now              time.Time
		alreadyConcluded bool
		concludedEpoch   int64
	)
	txErr := service.store.WithTransaction(ctx, func(tx store.TxStore) error {
		now = service.now().UTC()
		curMember, memErr := tx.Groups().FindMember(ctx, groupID, agentID)
		if memErr != nil {
			if errors.Is(memErr, store.ErrNotFound) {
				return ErrForbidden
			}
			return memErr
		}
		if !curMember.IsActive() {
			return ErrForbidden
		}
		curAgent, agErr := tx.Agents().FindAgent(ctx, agentID)
		if agErr != nil {
			if errors.Is(agErr, store.ErrNotFound) {
				return ErrForbidden
			}
			return agErr
		}
		if curAgent.RevokedAt != nil || !curAgent.ExpiresAt.After(now) {
			return ErrForbidden
		}
		if cErr := service.verifyTxActiveCircle(ctx, tx, curMember.CircleID); cErr != nil {
			return cErr
		}
		member = curMember
		grp, grpErr := tx.Groups().FindGroup(ctx, groupID)
		if grpErr != nil {
			return grpErr
		}
		if !grp.IsActive() {
			return ErrGroupArchived
		}
		var getErr error
		session, getErr = tx.MeetingSessions().GetMeetingSession(ctx, service.config.HubID, member.CircleID, sessionID)
		if getErr != nil {
			return getErr
		}
		if session.GroupID != groupID {
			return ErrForbidden
		}
		if !member.CanManageMembers() {
			sec, secErr := tx.GroupSecretaries().GetGroupSecretary(ctx, service.config.HubID, member.CircleID, groupID)
			if secErr != nil {
				if errors.Is(secErr, store.ErrNotFound) {
					return ErrForbidden
				}
				return secErr
			}
			if sec.State != hub.SecretaryActive || !sec.LeaseExpiresAt.After(now) || agentID != sec.AgentID {
				return ErrForbidden
			}
			if input.Epoch == nil || *input.Epoch != sec.Epoch {
				return ErrForbidden
			}
			concludedEpoch = sec.Epoch
		} else {
			if input.Epoch != nil {
				sec, secErr := tx.GroupSecretaries().GetGroupSecretary(ctx, service.config.HubID, member.CircleID, groupID)
				if secErr != nil {
					if errors.Is(secErr, store.ErrNotFound) {
						return ErrForbidden
					}
					return secErr
				}
				if sec.State != hub.SecretaryActive || !sec.LeaseExpiresAt.After(now) || *input.Epoch != sec.Epoch {
					return ErrForbidden
				}
				concludedEpoch = sec.Epoch
			} else if sec, secErr := tx.GroupSecretaries().GetGroupSecretary(ctx, service.config.HubID, member.CircleID, groupID); secErr == nil && sec.State == hub.SecretaryActive && sec.LeaseExpiresAt.After(now) {
				concludedEpoch = sec.Epoch
			} else if secErr != nil && !errors.Is(secErr, store.ErrNotFound) {
				return secErr
			}
		}
		if session.State == hub.MeetingSessionConcluded {
			alreadyConcluded = true
			return nil
		}
		if session.State != hub.MeetingSessionOpen && session.State != hub.MeetingSessionSynthesizing {
			return fmt.Errorf("%w: meeting session in state %s cannot be concluded", store.ErrInvalidState, session.State)
		}
		return tx.MeetingSessions().UpdateMeetingSessionState(ctx, service.config.HubID, member.CircleID, sessionID, session.State, hub.MeetingSessionConcluded, &now, agentID, concludedEpoch)
	})
	if txErr != nil {
		return hub.MeetingSession{}, txErr
	}
	if alreadyConcluded {
		return session, nil
	}
	session.State = hub.MeetingSessionConcluded
	session.ConcludedAt = &now
	session.ConcludedByAgentID = agentID
	session.ConcludedEpoch = concludedEpoch

	service.audit(ctx, hub.Event{
		Type:          hub.EventMeetingSessionConcluded,
		CircleID:      member.CircleID,
		ActorAgentID:  agentID,
		TargetAgentID: groupID,
		Details: map[string]any{
			"groupId":   groupID,
			"sessionId": sessionID,
			"decisions": input.Decisions,
			"actions":   input.Actions,
		},
	})
	return session, nil
}

func (service *Service) GetMeetingSession(ctx context.Context, agentID, token, groupID, sessionID string) (hub.MeetingSession, error) {
	member, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return hub.MeetingSession{}, err
	}
	session, err := service.store.MeetingSessions().GetMeetingSession(ctx, service.config.HubID, member.CircleID, sessionID)
	if err != nil {
		return hub.MeetingSession{}, err
	}
	if session.GroupID != groupID {
		return hub.MeetingSession{}, store.ErrNotFound
	}
	return session, nil
}

func (service *Service) ListMeetingSessions(ctx context.Context, agentID, token, groupID string, limit int) ([]hub.MeetingSession, error) {
	member, err := service.requireActiveGroupMember(ctx, agentID, token, groupID)
	if err != nil {
		return nil, err
	}
	return service.store.MeetingSessions().ListMeetingSessions(ctx, service.config.HubID, member.CircleID, groupID, limit)
}

func generateSessionID() (string, error) {
	bytes := make([]byte, 8)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate session id: %w", err)
	}
	return "sess-" + hex.EncodeToString(bytes), nil
}
