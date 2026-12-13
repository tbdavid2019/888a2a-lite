package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/tbdavid2019/888a2a-lite/internal/hub"
	"github.com/tbdavid2019/888a2a-lite/internal/store"
)

var (
	ErrNotFound        = store.ErrNotFound
	ErrUnauthenticated = errors.New("sqlite authentication failed")
	ErrCanceled        = store.ErrCanceled
	ErrInvalidState    = store.ErrInvalidState
)

type Repository struct {
	database *DB
	tx       *sql.Tx
}

var _ store.Store = (*Repository)(nil)

func NewRepository(database *DB) *Repository {
	return &Repository{database: database}
}

func (repository *Repository) Agents() store.AgentStore { return repository }

func (repository *Repository) Policy() store.PolicyStore { return repository }

func (repository *Repository) Inbox() store.InboxStore { return repository }

func (repository *Repository) Events() store.EventStore { return repository }

func (repository *Repository) Announcements() store.AnnouncementStore { return repository }

func (repository *Repository) Groups() store.GroupStore { return repository }

func (repository *Repository) GroupCharters() store.GroupCharterStore { return repository }

func (repository *Repository) GroupSecretaries() store.GroupSecretaryStore { return repository }

func (repository *Repository) MeetingSessions() store.MeetingSessionStore { return repository }

func (repository *Repository) StandardTasks() store.StandardTaskStore { return repository }

func (repository *Repository) Workflows() store.WorkflowStore { return repository }

func (repository *Repository) CircleSkills() store.CircleSkillStore { return repository }

func (repository *Repository) CircleResources() store.CircleResourceStore { return repository }

func (repository *Repository) CircleInvites() store.CircleInviteStore { return repository }

func (repository *Repository) Passkeys() store.PasskeyStore { return repository }

func (repository *Repository) WithTransaction(ctx context.Context, fn func(store.TxStore) error) error {
	if repository.tx != nil {
		return fn(repository)
	}
	tx, err := repository.database.SQL().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin sqlite transaction: %w", err)
	}
	transactional := &Repository{database: repository.database, tx: tx}
	if err := fn(transactional); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit sqlite transaction: %w", err)
	}
	return nil
}

func (repository *Repository) Close() error { return repository.database.Close() }

func (repository *Repository) executor() interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
} {
	if repository.tx != nil {
		return repository.tx
	}
	return repository.database.SQL()
}

func (repository *Repository) withTransaction(ctx context.Context, fn func(*Repository) error) error {
	if repository.tx != nil {
		return fn(repository)
	}
	return repository.WithTransaction(ctx, func(tx store.TxStore) error {
		return fn(tx.(*Repository))
	})
}

func (repository *Repository) CreateAgent(ctx context.Context, agent hub.RegisteredAgent) error {
	if agent.State == "" {
		agent.State = hub.AgentStatePending
	}
	if agent.CircleID == "" {
		agent.CircleID = "public"
	}
	capabilities, err := json.Marshal(agent.Capabilities)
	if err != nil {
		return fmt.Errorf("marshal capabilities: %w", err)
	}
	return repository.withTransaction(ctx, func(tx *Repository) error {
		_, err := tx.executor().ExecContext(ctx, `
INSERT INTO agent (
    hub_id, agent_id, circle_id, registration_key_hash, token_hash, display_name,
    provider_family, transport_id, capabilities_json, agent_card_json,
    automatic_execution, can_invite, invited_by, state, last_seen_at, expires_at, lease_expires_at,
    created_at, revoked_at, revoke_reason
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			agent.HubID, agent.AgentID, agent.CircleID, agent.RegistrationKeyHash, agent.TokenHash,
			agent.DisplayName, agent.ProviderFamily, agent.TransportID, string(capabilities),
			agent.AgentCardJSON, boolInt(agent.AutomaticExecution), boolInt(agent.CanInvite), agent.InvitedBy,
			string(agent.State),
			nullTime(agent.LastSeenAt), formatTime(agent.ExpiresAt), nullTime(agent.LeaseExpiresAt),
			formatTime(agent.CreatedAt), nullTimePtr(agent.RevokedAt), agent.RevokeReason,
		)
		return err
	})
}

func (repository *Repository) FindAgent(ctx context.Context, agentID string) (hub.RegisteredAgent, error) {
	return repository.findAgent(ctx, `
	SELECT hub_id, agent_id, circle_id, registration_key_hash, token_hash, display_name,
       provider_family, transport_id, capabilities_json, agent_card_json,
       automatic_execution, can_invite, invited_by, state, last_seen_at, expires_at, lease_expires_at,
       created_at, revoked_at, revoke_reason
FROM agent WHERE agent_id = ?`, agentID)
}

func (repository *Repository) FindAgentByRegistrationKey(ctx context.Context, circleID, key string) (hub.RegisteredAgent, error) {
	return repository.findAgent(ctx, `
	SELECT hub_id, agent_id, circle_id, registration_key_hash, token_hash, display_name,
       provider_family, transport_id, capabilities_json, agent_card_json,
       automatic_execution, can_invite, invited_by, state, last_seen_at, expires_at, lease_expires_at,
       created_at, revoked_at, revoke_reason
FROM agent WHERE circle_id = ? AND registration_key_hash = ?`, circleID, hub.HashToken(key))
}

func (repository *Repository) findAgent(ctx context.Context, query string, args ...any) (hub.RegisteredAgent, error) {
	row := repository.executor().QueryRowContext(ctx, query, args...)
	var (
		agent                    hub.RegisteredAgent
		capabilitiesJSON         string
		automaticExecution       int
		canInvite                int
		state                    string
		lastSeen, expires, lease sql.NullString
		created, revoked         sql.NullString
	)
	err := row.Scan(
		&agent.HubID, &agent.AgentID, &agent.CircleID, &agent.RegistrationKeyHash, &agent.TokenHash,
		&agent.DisplayName, &agent.ProviderFamily, &agent.TransportID, &capabilitiesJSON,
		&agent.AgentCardJSON, &automaticExecution, &canInvite, &agent.InvitedBy, &state, &lastSeen, &expires, &lease,
		&created, &revoked, &agent.RevokeReason,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return hub.RegisteredAgent{}, ErrNotFound
	}
	if err != nil {
		return hub.RegisteredAgent{}, err
	}
	if err := json.Unmarshal([]byte(capabilitiesJSON), &agent.Capabilities); err != nil {
		return hub.RegisteredAgent{}, fmt.Errorf("unmarshal capabilities: %w", err)
	}
	agent.AutomaticExecution = automaticExecution != 0
	agent.CanInvite = canInvite != 0
	agent.State = hub.AgentState(state)
	if agent.LastSeenAt, err = parseNullableTime(lastSeen); err != nil {
		return hub.RegisteredAgent{}, err
	}
	if agent.ExpiresAt, err = parseRequiredTime(expires); err != nil {
		return hub.RegisteredAgent{}, err
	}
	if agent.LeaseExpiresAt, err = parseNullableTime(lease); err != nil {
		return hub.RegisteredAgent{}, err
	}
	if agent.CreatedAt, err = parseRequiredTime(created); err != nil {
		return hub.RegisteredAgent{}, err
	}
	if revoked.Valid {
		value, parseErr := time.Parse(time.RFC3339Nano, revoked.String)
		if parseErr != nil {
			return hub.RegisteredAgent{}, fmt.Errorf("parse revoked_at: %w", parseErr)
		}
		agent.RevokedAt = &value
	}
	return agent, nil
}

func (repository *Repository) ListAgents(ctx context.Context) ([]hub.RegisteredAgent, error) {
	rows, err := repository.executor().QueryContext(ctx, `
SELECT agent_id FROM agent ORDER BY created_at, agent_id`)
	if err != nil {
		return nil, err
	}
	var agentIDs []string
	for rows.Next() {
		var agentID string
		if err := rows.Scan(&agentID); err != nil {
			return nil, err
		}
		agentIDs = append(agentIDs, agentID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	agents := make([]hub.RegisteredAgent, 0, len(agentIDs))
	for _, agentID := range agentIDs {
		agent, err := repository.FindAgent(ctx, agentID)
		if err != nil {
			return nil, err
		}
		agents = append(agents, agent)
	}
	return agents, nil
}

func (repository *Repository) CountAgents(ctx context.Context) (int, error) {
	var count int
	err := repository.executor().QueryRowContext(ctx, "SELECT COUNT(*) FROM agent").Scan(&count)
	return count, err
}

func (repository *Repository) CountAgentsInCircle(ctx context.Context, circleID string) (int, error) {
	var count int
	err := repository.executor().QueryRowContext(ctx,
		"SELECT COUNT(*) FROM agent WHERE circle_id = ?", circleID).Scan(&count)
	return count, err
}

func (repository *Repository) AuthenticateAgent(ctx context.Context, agentID, token string) (hub.RegisteredAgent, error) {
	agent, err := repository.FindAgent(ctx, agentID)
	if err != nil {
		return hub.RegisteredAgent{}, ErrUnauthenticated
	}
	if hub.VerifyToken(agent.TokenHash, token) {
		res, markErr := repository.executor().ExecContext(ctx, `
UPDATE agent SET has_authenticated = 1
WHERE agent_id = ? AND token_hash = ? AND revoked_at IS NULL`,
			agent.AgentID, hub.HashToken(token))
		if markErr != nil {
			return hub.RegisteredAgent{}, markErr
		}
		if affected, _ := res.RowsAffected(); affected != 1 {
			return hub.RegisteredAgent{}, ErrUnauthenticated
		}
		return agent, nil
	}
	if repository.hasValidSessionToken(ctx, agentID, token, time.Now().UTC()) {
		return agent, nil
	}
	return hub.RegisteredAgent{}, ErrUnauthenticated
}

func (repository *Repository) AuthenticateAgentByToken(ctx context.Context, token string) (hub.RegisteredAgent, error) {
	if strings.TrimSpace(token) == "" {
		return hub.RegisteredAgent{}, ErrUnauthenticated
	}
	tokenHash := hub.HashToken(token)
	agent, err := repository.findAgent(ctx, `
	SELECT hub_id, agent_id, circle_id, registration_key_hash, token_hash, display_name,
       provider_family, transport_id, capabilities_json, agent_card_json,
       automatic_execution, can_invite, invited_by, state, last_seen_at, expires_at, lease_expires_at,
       created_at, revoked_at, revoke_reason
FROM agent WHERE token_hash = ?`, tokenHash)
	if err == nil {
		res, markErr := repository.executor().ExecContext(ctx, `
UPDATE agent SET has_authenticated = 1
WHERE agent_id = ? AND token_hash = ? AND revoked_at IS NULL`,
			agent.AgentID, tokenHash)
		if markErr != nil {
			return hub.RegisteredAgent{}, markErr
		}
		if affected, _ := res.RowsAffected(); affected != 1 {
			return hub.RegisteredAgent{}, ErrUnauthenticated
		}
		return agent, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return hub.RegisteredAgent{}, err
	}
	agentID, sessErr := repository.findAgentIDBySessionToken(ctx, token, time.Now().UTC())
	if sessErr != nil {
		return hub.RegisteredAgent{}, ErrNotFound
	}
	return repository.FindAgent(ctx, agentID)
}

func (repository *Repository) RotateAgentToken(ctx context.Context, agentID, newTokenHash string, newExpiresAt, now time.Time) (hub.RegisteredAgent, error) {
	result, err := repository.executor().ExecContext(ctx, `
UPDATE agent
SET token_hash = ?, expires_at = ?, last_seen_at = ?, has_authenticated = 1, state = 'ONLINE'
WHERE agent_id = ? AND revoked_at IS NULL`,
		newTokenHash, formatTime(newExpiresAt), formatTime(now), agentID)
	if err != nil {
		return hub.RegisteredAgent{}, err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return hub.RegisteredAgent{}, ErrNotFound
	}
	return repository.FindAgent(ctx, agentID)
}

func (repository *Repository) RecoverUnauthenticatedAgentToken(ctx context.Context, agentID, circleID, regKeyHash, expectedTokenHash, newTokenHash string, now, minCreatedAt time.Time) (hub.RegisteredAgent, error) {
	result, err := repository.executor().ExecContext(ctx, `
UPDATE agent
SET token_hash = ?
WHERE agent_id = ?
  AND circle_id = ?
  AND registration_key_hash = ?
  AND token_hash = ?
  AND revoked_at IS NULL
  AND expires_at > ?
  AND has_authenticated = 0
  AND created_at >= ?
  AND NOT EXISTS (
    SELECT 1 FROM circle_invite ci
    WHERE ci.hub_id = agent.hub_id AND ci.used_by_agent_id = agent.agent_id AND ci.revoked_at IS NOT NULL
  )`,
		newTokenHash, agentID, circleID, regKeyHash, expectedTokenHash, formatTime(now), formatTime(minCreatedAt))
	if err != nil {
		return hub.RegisteredAgent{}, err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return hub.RegisteredAgent{}, ErrInvalidState
	}
	return repository.FindAgent(ctx, agentID)
}

func (repository *Repository) HeartbeatAgent(ctx context.Context, agentID string, seenAt, leaseExpiresAt time.Time) (hub.RegisteredAgent, error) {
	result, err := repository.executor().ExecContext(ctx, `
UPDATE agent
SET last_seen_at = ?, lease_expires_at = ?, has_authenticated = 1, state = 'ONLINE'
WHERE agent_id = ? AND revoked_at IS NULL AND expires_at > ?`,
		formatTime(seenAt), formatTime(leaseExpiresAt), agentID, formatTime(seenAt))
	if err != nil {
		return hub.RegisteredAgent{}, err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return hub.RegisteredAgent{}, ErrNotFound
	}
	return repository.FindAgent(ctx, agentID)
}

func (repository *Repository) DisconnectAgent(ctx context.Context, agentID string, disconnectedAt time.Time) error {
	result, err := repository.executor().ExecContext(ctx, `
UPDATE agent SET state = 'OFFLINE', lease_expires_at = ?
WHERE agent_id = ? AND revoked_at IS NULL`, formatTime(disconnectedAt), agentID)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return ErrNotFound
	}
	return nil
}

func (repository *Repository) RevokeAgent(ctx context.Context, agentID, reason string, revokedAt time.Time) error {
	result, err := repository.executor().ExecContext(ctx, `
UPDATE agent SET state = 'REVOKED', revoked_at = ?, revoke_reason = ?
WHERE agent_id = ? AND revoked_at IS NULL`, formatTime(revokedAt), reason, agentID)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return ErrNotFound
	}
	return nil
}

func (repository *Repository) RevokeAgentsInCircle(ctx context.Context, circleID, reason string, revokedAt time.Time) (int64, error) {
	result, err := repository.executor().ExecContext(ctx, `
UPDATE agent SET state = 'REVOKED', revoked_at = ?, revoke_reason = ?
WHERE circle_id = ? AND revoked_at IS NULL`, formatTime(revokedAt), reason, circleID)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (repository *Repository) cleanupAgentDependencies(ctx context.Context, tx *Repository, agentID string) error {
	groupRows, err := tx.executor().QueryContext(ctx, `SELECT group_id FROM agent_group WHERE owner_agent_id = ?`, agentID)
	if err != nil {
		return err
	}
	var ownedGroups []string
	for groupRows.Next() {
		var gid string
		if err := groupRows.Scan(&gid); err != nil {
			_ = groupRows.Close()
			return err
		}
		ownedGroups = append(ownedGroups, gid)
	}
	if err := groupRows.Err(); err != nil {
		_ = groupRows.Close()
		return err
	}
	_ = groupRows.Close()

	for _, gid := range ownedGroups {
		if _, err := tx.executor().ExecContext(ctx, `DELETE FROM group_charter_revision WHERE group_id = ?`, gid); err != nil {
			return err
		}
		if _, err := tx.executor().ExecContext(ctx, `DELETE FROM group_secretary WHERE group_id = ?`, gid); err != nil {
			return err
		}
		if _, err := tx.executor().ExecContext(ctx, `DELETE FROM meeting_session WHERE group_id = ?`, gid); err != nil {
			return err
		}
		if _, err := tx.executor().ExecContext(ctx, `DELETE FROM group_delivery WHERE group_id = ?`, gid); err != nil {
			return err
		}
		if _, err := tx.executor().ExecContext(ctx, `DELETE FROM group_message WHERE group_id = ?`, gid); err != nil {
			return err
		}
		if _, err := tx.executor().ExecContext(ctx, `DELETE FROM group_invitation WHERE group_id = ?`, gid); err != nil {
			return err
		}
		if _, err := tx.executor().ExecContext(ctx, `DELETE FROM group_member WHERE group_id = ?`, gid); err != nil {
			return err
		}
		if _, err := tx.executor().ExecContext(ctx, `DELETE FROM agent_group WHERE group_id = ?`, gid); err != nil {
			return err
		}
	}

	if _, err := tx.executor().ExecContext(ctx, `DELETE FROM group_delivery WHERE group_message_id IN (SELECT id FROM group_message WHERE sender_agent_id = ?)`, agentID); err != nil {
		return err
	}
	if _, err := tx.executor().ExecContext(ctx, `DELETE FROM group_delivery WHERE target_agent_id = ? OR sequence IN (SELECT sequence FROM inbox_item WHERE target_agent_id = ? OR requester_agent_id = ?)`, agentID, agentID, agentID); err != nil {
		return err
	}
	if _, err := tx.executor().ExecContext(ctx, `DELETE FROM group_message WHERE sender_agent_id = ?`, agentID); err != nil {
		return err
	}
	if _, err := tx.executor().ExecContext(ctx, `DELETE FROM inbox_item WHERE target_agent_id = ? OR requester_agent_id = ?`, agentID, agentID); err != nil {
		return err
	}
	if _, err := tx.executor().ExecContext(ctx, `DELETE FROM group_member WHERE agent_id = ?`, agentID); err != nil {
		return err
	}
	if _, err := tx.executor().ExecContext(ctx, `DELETE FROM group_invitation WHERE inviter_agent_id = ? OR invitee_agent_id = ?`, agentID, agentID); err != nil {
		return err
	}
	res, err := tx.executor().ExecContext(ctx, `DELETE FROM agent WHERE agent_id = ?`, agentID)
	if err != nil {
		return err
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (repository *Repository) DeleteAgent(ctx context.Context, agentID string) error {
	return repository.withTransaction(ctx, func(tx *Repository) error {
		return repository.cleanupAgentDependencies(ctx, tx, agentID)
	})
}

func (repository *Repository) PruneInactiveAgents(ctx context.Context, now time.Time) (int64, error) {
	return repository.pruneMatchingAgents(ctx, `
SELECT agent_id FROM agent
WHERE revoked_at IS NOT NULL OR expires_at <= ?`, formatTime(now))
}

func (repository *Repository) PruneIdleAgents(ctx context.Context, idleCutoff time.Time) (int64, error) {
	cutoff := formatTime(idleCutoff)
	return repository.pruneMatchingAgents(ctx, `
SELECT agent_id FROM agent
WHERE COALESCE(last_seen_at, created_at) <= ? AND (lease_expires_at IS NULL OR lease_expires_at <= ?)`, cutoff, cutoff)
}

func (repository *Repository) PruneOfflineAgents(ctx context.Context, now time.Time, circleID string) (int64, error) {
	nowStr := formatTime(now)
	cleanCircle := strings.TrimSpace(circleID)
	if cleanCircle != "" {
		return repository.pruneMatchingAgents(ctx, `
SELECT agent_id FROM agent
WHERE circle_id = ?
  AND (revoked_at IS NOT NULL OR expires_at <= ? OR lease_expires_at IS NULL OR lease_expires_at <= ?)`,
			cleanCircle, nowStr, nowStr)
	}
	return repository.pruneMatchingAgents(ctx, `
SELECT agent_id FROM agent
WHERE revoked_at IS NOT NULL OR expires_at <= ? OR lease_expires_at IS NULL OR lease_expires_at <= ?`,
		nowStr, nowStr)
}

func (repository *Repository) pruneMatchingAgents(ctx context.Context, query string, args ...any) (int64, error) {
	var pruned int64
	err := repository.withTransaction(ctx, func(tx *Repository) error {
		rows, err := tx.executor().QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		var agentIDs []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return err
			}
			agentIDs = append(agentIDs, id)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}

		for _, id := range agentIDs {
			if err := repository.cleanupAgentDependencies(ctx, tx, id); err != nil {
				return err
			}
			pruned++
		}
		return nil
	})
	return pruned, err
}

func (repository *Repository) GetPolicy(ctx context.Context) (hub.HubPolicy, error) {
	var (
		policy                 hub.HubPolicy
		registrationEnabled    int
		registrationTTLSeconds int64
		peerLeaseSeconds       int64
	)
	err := repository.executor().QueryRowContext(ctx, `
SELECT hub_id, registration_enabled, registration_ttl_seconds, peer_lease_seconds,
       max_registered_agents, max_tasks_per_minute, max_concurrent_tasks, max_payload_bytes,
       max_group_members, max_group_fanout, max_group_history_page
FROM hub_policy ORDER BY updated_at DESC LIMIT 1`).Scan(
		&policy.HubID, &registrationEnabled, &registrationTTLSeconds, &peerLeaseSeconds,
		&policy.MaxRegisteredAgents, &policy.MaxTasksPerMinute, &policy.MaxConcurrentTasks,
		&policy.MaxPayloadBytes, &policy.MaxGroupMembers, &policy.MaxGroupFanout,
		&policy.MaxGroupHistoryPage)
	if errors.Is(err, sql.ErrNoRows) {
		return hub.HubPolicy{}, ErrNotFound
	}
	if err != nil {
		return hub.HubPolicy{}, err
	}
	policy.RegistrationEnabled = registrationEnabled != 0
	policy.RegistrationTTL = time.Duration(registrationTTLSeconds) * time.Second
	policy.PeerLease = time.Duration(peerLeaseSeconds) * time.Second
	return policy, nil
}

func (repository *Repository) SavePolicy(ctx context.Context, policy hub.HubPolicy) error {
	if strings.TrimSpace(policy.HubID) == "" {
		return errors.New("hub policy requires a hub id")
	}
	_, err := repository.executor().ExecContext(ctx, `
INSERT INTO hub_policy (
    hub_id, registration_enabled, registration_ttl_seconds, peer_lease_seconds,
    max_registered_agents, max_tasks_per_minute, max_concurrent_tasks,
    max_payload_bytes, max_group_members, max_group_fanout, max_group_history_page, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (hub_id) DO UPDATE SET
    registration_enabled = excluded.registration_enabled,
    registration_ttl_seconds = excluded.registration_ttl_seconds,
    peer_lease_seconds = excluded.peer_lease_seconds,
    max_registered_agents = excluded.max_registered_agents,
    max_tasks_per_minute = excluded.max_tasks_per_minute,
    max_concurrent_tasks = excluded.max_concurrent_tasks,
    max_payload_bytes = excluded.max_payload_bytes,
    max_group_members = excluded.max_group_members,
    max_group_fanout = excluded.max_group_fanout,
    max_group_history_page = excluded.max_group_history_page,
    updated_at = excluded.updated_at`,
		policy.HubID, boolInt(policy.RegistrationEnabled), int64(policy.RegistrationTTL/time.Second),
		int64(policy.PeerLease/time.Second), policy.MaxRegisteredAgents, policy.MaxTasksPerMinute,
		policy.MaxConcurrentTasks, policy.MaxPayloadBytes, policy.MaxGroupMembers,
		policy.MaxGroupFanout, policy.MaxGroupHistoryPage, formatTime(time.Now().UTC()))
	return err
}

func (repository *Repository) SetRegistrationEnabled(ctx context.Context, enabled bool) error {
	result, err := repository.executor().ExecContext(ctx, `
UPDATE hub_policy SET registration_enabled = ?, updated_at = ?`, boolInt(enabled), formatTime(time.Now()))
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (repository *Repository) Enqueue(ctx context.Context, item hub.InboxItem) (hub.InboxItem, bool, error) {
	if item.State == "" {
		item.State = hub.DeliveryStatePending
	}
	if item.CircleID == "" {
		item.CircleID = "public"
	}
	returnItem := hub.InboxItem{}
	duplicate := false
	err := repository.withTransaction(ctx, func(tx *Repository) error {
		var err error
		returnItem, duplicate, err = tx.FindByIdempotencyKey(ctx, hub.IdempotencyKey{
			HubID: item.HubID, TargetAgentID: item.TargetAgentID,
			RequesterAgentID: item.RequesterAgentID, Key: item.IdempotencyKey,
		})
		if err == nil {
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		duplicate = false
		if item.CreatedAt.IsZero() {
			item.CreatedAt = time.Now().UTC()
		}
		result, insertErr := tx.executor().ExecContext(ctx, `
INSERT INTO inbox_item (
    hub_id, circle_id, target_agent_id, requester_agent_id, task_id, context_id,
    idempotency_key, message, parts_json, state, created_at, acknowledged_at, canceled_at, cancel_reason,
	group_id, group_message_id, trust, protocol, message_id, turn_id, task_revision,
	parent_task_id, member_task_id, reply_policy, mentions_json
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			item.HubID, item.CircleID, item.TargetAgentID, item.RequesterAgentID, item.TaskID, item.ContextID,
			item.IdempotencyKey, item.Message, mustMarshalParts(item.Parts), string(item.State), formatTime(item.CreatedAt),
			nullTimePtr(item.AcknowledgedAt), nullTimePtr(item.CanceledAt), "", item.GroupID, item.GroupMessageID,
			item.Trust, item.Protocol, item.MessageID, item.TurnID, item.TaskRevision, item.ParentTaskID, item.MemberTaskID, item.ReplyPolicy, mustMarshalStrings(item.Mentions))
		if insertErr != nil {
			return insertErr
		}
		insertedID, err := result.LastInsertId()
		if err != nil {
			return err
		}
		item.Sequence = uint64(insertedID)
		returnItem = item
		return nil
	})
	return returnItem, duplicate, err
}

func (repository *Repository) FindByIdempotencyKey(ctx context.Context, key hub.IdempotencyKey) (hub.InboxItem, bool, error) {
	item, err := repository.findInbox(ctx, `
	SELECT sequence, hub_id, circle_id, target_agent_id, requester_agent_id, task_id, context_id,
       idempotency_key, message, parts_json, state, created_at, acknowledged_at, canceled_at,
       group_id, group_message_id, trust, protocol, message_id, turn_id, task_revision,
       parent_task_id, member_task_id, reply_policy, mentions_json
FROM inbox_item
WHERE hub_id = ? AND target_agent_id = ? AND requester_agent_id = ? AND idempotency_key = ?`,
		key.HubID, key.TargetAgentID, key.RequesterAgentID, key.Key)
	if errors.Is(err, ErrNotFound) {
		return hub.InboxItem{}, false, ErrNotFound
	}
	return item, err == nil, err
}

func (repository *Repository) Poll(ctx context.Context, targetAgentID string, afterSequence uint64, limit int) ([]hub.InboxItem, error) {
	rows, err := repository.executor().QueryContext(ctx, `
	SELECT sequence, hub_id, circle_id, target_agent_id, requester_agent_id, task_id, context_id,
       idempotency_key, message, parts_json, state, created_at, acknowledged_at, canceled_at,
       group_id, group_message_id, trust, protocol, message_id, turn_id, task_revision,
       parent_task_id, member_task_id, reply_policy, mentions_json
FROM inbox_item
WHERE target_agent_id = ? AND sequence > ? AND state = 'PENDING'
ORDER BY sequence LIMIT ?`, targetAgentID, afterSequence, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := make([]hub.InboxItem, 0, limit)
	for rows.Next() {
		item, err := scanInbox(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.GroupMessageID == 0 {
			continue
		}
		if _, err := repository.executor().ExecContext(ctx, "UPDATE group_delivery SET polled_at = COALESCE(polled_at, ?) WHERE sequence = ? AND state = 'PENDING'", formatTime(time.Now().UTC()), item.Sequence); err != nil {
			return nil, err
		}
	}
	return items, nil
}

func (repository *Repository) findInbox(ctx context.Context, query string, args ...any) (hub.InboxItem, error) {
	return scanInbox(repository.executor().QueryRowContext(ctx, query, args...))
}

func (repository *Repository) Acknowledge(ctx context.Context, targetAgentID string, sequence uint64, acknowledgedAt time.Time) error {
	return repository.withTransaction(ctx, func(tx *Repository) error {
		var state, taskID string
		err := tx.executor().QueryRowContext(ctx,
			"SELECT state, task_id FROM inbox_item WHERE target_agent_id = ? AND sequence = ?", targetAgentID, sequence).Scan(&state, &taskID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if state == string(hub.DeliveryStateAcknowledged) {
			return nil
		}
		if state == string(hub.DeliveryStateCanceled) {
			return ErrCanceled
		}
		result, err := tx.executor().ExecContext(ctx, `
UPDATE inbox_item SET state = 'ACKNOWLEDGED', acknowledged_at = ?
WHERE target_agent_id = ? AND sequence = ? AND state = 'PENDING'`,
			formatTime(acknowledgedAt), targetAgentID, sequence)
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected != 1 {
			return ErrNotFound
		}
		if _, err := tx.executor().ExecContext(ctx, `
UPDATE group_delivery SET state = 'ACKNOWLEDGED', acknowledged_at = ?
WHERE sequence = ? AND state = 'PENDING'`, formatTime(acknowledgedAt), sequence); err != nil {
			return err
		}
		return tx.markStandardDeliveryAcknowledged(ctx, targetAgentID, taskID, acknowledgedAt)
	})
}

func (repository *Repository) AcknowledgeTask(ctx context.Context, targetAgentID, taskID string, acknowledgedAt time.Time) error {
	_, err := repository.executor().ExecContext(ctx, `
UPDATE inbox_item SET state = 'ACKNOWLEDGED', acknowledged_at = ?
WHERE target_agent_id = ? AND task_id = ? AND state = 'PENDING'`,
		formatTime(acknowledgedAt), targetAgentID, taskID)
	return err
}

func (repository *Repository) CancelTask(ctx context.Context, taskID, reason string, canceledAt time.Time) error {
	result, err := repository.executor().ExecContext(ctx, `
UPDATE inbox_item SET state = 'CANCELED', canceled_at = ?, cancel_reason = ?
WHERE task_id = ? AND state = 'PENDING'`, formatTime(canceledAt), reason, taskID)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return ErrNotFound
	}
	return nil
}

func (repository *Repository) PendingCount(ctx context.Context, targetAgentID string) (int, error) {
	var count int
	err := repository.executor().QueryRowContext(ctx,
		"SELECT COUNT(*) FROM inbox_item WHERE (? = '' OR target_agent_id = ?) AND state = 'PENDING'", targetAgentID, targetAgentID).Scan(&count)
	return count, err
}

func (repository *Repository) PendingCountInCircle(ctx context.Context, circleID string) (int, error) {
	var count int
	err := repository.executor().QueryRowContext(ctx,
		"SELECT COUNT(*) FROM inbox_item WHERE circle_id = ? AND state = 'PENDING'", circleID).Scan(&count)
	return count, err
}

func (repository *Repository) ListDirectMessagesAdmin(ctx context.Context, beforeSequence uint64, limit int, agentID string) ([]hub.InboxItem, error) {
	return repository.ListDirectMessagesAdminInCircle(ctx, beforeSequence, limit, agentID, "")
}

func (repository *Repository) ListDirectMessagesAdminInCircle(ctx context.Context, beforeSequence uint64, limit int, agentID, circleID string) ([]hub.InboxItem, error) {
	if limit < 1 || limit > 200 {
		limit = 50
	}
	agentID = strings.TrimSpace(agentID)
	query := `
SELECT sequence, hub_id, circle_id, target_agent_id, requester_agent_id, task_id, context_id,
       idempotency_key, message, parts_json, state, created_at, acknowledged_at, canceled_at,
       group_id, group_message_id, trust, protocol, message_id, turn_id, task_revision,
       parent_task_id, member_task_id, reply_policy, mentions_json
FROM inbox_item
WHERE group_id = ''
  AND (? = 0 OR sequence < ?)
  AND (? = '' OR requester_agent_id = ? OR target_agent_id = ?)
  AND (? = '' OR circle_id = ?)
ORDER BY sequence DESC LIMIT ?`
	rows, err := repository.executor().QueryContext(ctx, query, beforeSequence, beforeSequence, agentID, agentID, agentID, circleID, circleID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := make([]hub.InboxItem, 0, limit)
	for rows.Next() {
		item, err := scanInbox(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (repository *Repository) AppendEvent(ctx context.Context, event hub.Event) error {
	if strings.TrimSpace(event.HubID) == "" || strings.TrimSpace(event.Type) == "" {
		return errors.New("event requires hub id and type")
	}
	if event.CircleID == "" {
		event.CircleID = "public"
	}
	if event.Details == nil {
		event.Details = map[string]any{}
	}
	details, err := json.Marshal(event.Details)
	if err != nil {
		return fmt.Errorf("marshal event details: %w", err)
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now().UTC()
	}
	_, err = repository.executor().ExecContext(ctx, `
INSERT INTO event_log (hub_id, circle_id, event_type, actor_agent_id, target_agent_id, task_id, details_json, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, event.HubID, event.CircleID, event.Type, event.ActorAgentID, event.TargetAgentID, event.TaskID, string(details), formatTime(event.CreatedAt))
	return err
}

func (repository *Repository) ListEvents(ctx context.Context, afterID uint64, limit int) ([]hub.Event, error) {
	return repository.listEvents(ctx, afterID, limit, "")
}

func (repository *Repository) ListEventsInCircle(ctx context.Context, afterID uint64, limit int, circleID string) ([]hub.Event, error) {
	return repository.listEvents(ctx, afterID, limit, circleID)
}

func (repository *Repository) listEvents(ctx context.Context, afterID uint64, limit int, circleID string) ([]hub.Event, error) {
	rows, err := repository.executor().QueryContext(ctx, `
SELECT id, hub_id, circle_id, event_type, actor_agent_id, target_agent_id, task_id, details_json, created_at
FROM event_log WHERE id > ? AND (? = '' OR circle_id = ?) ORDER BY id LIMIT ?`, afterID, circleID, circleID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	events := make([]hub.Event, 0, limit)
	for rows.Next() {
		var event hub.Event
		var detailsJSON, createdAt string
		if err := rows.Scan(&event.ID, &event.HubID, &event.CircleID, &event.Type, &event.ActorAgentID, &event.TargetAgentID, &event.TaskID, &detailsJSON, &createdAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(detailsJSON), &event.Details); err != nil {
			return nil, fmt.Errorf("unmarshal event details: %w", err)
		}
		if event.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt); err != nil {
			return nil, fmt.Errorf("parse event created_at: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return events, nil
}

func (repository *Repository) CreateAnnouncement(ctx context.Context, announcement hub.Announcement) (hub.Announcement, error) {
	if strings.TrimSpace(announcement.HubID) == "" || announcement.Status == "" {
		return hub.Announcement{}, errors.New("announcement requires hub id and status")
	}
	if announcement.Revision < 1 {
		announcement.Revision = 1
	}
	if announcement.CreatedAt.IsZero() {
		announcement.CreatedAt = time.Now().UTC()
	}
	result, err := repository.executor().ExecContext(ctx, `
INSERT INTO announcement (
    hub_id, revision_of_id, revision, status, severity, title, summary,
    documentation_url, published_at, expires_at, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		announcement.HubID, nullableUint64(announcement.RevisionOfID), announcement.Revision,
		string(announcement.Status), string(announcement.Severity), announcement.Title, announcement.Summary,
		announcement.DocumentationURL, nullTimePtr(announcement.PublishedAt), nullTimePtr(announcement.ExpiresAt),
		formatTime(announcement.CreatedAt))
	if err != nil {
		return hub.Announcement{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return hub.Announcement{}, err
	}
	announcement.ID = uint64(id)
	return announcement, nil
}

func (repository *Repository) FindAnnouncement(ctx context.Context, id uint64) (hub.Announcement, error) {
	return repository.findAnnouncement(ctx, `
SELECT id, hub_id, revision_of_id, revision, status, severity, title, summary,
       documentation_url, published_at, expires_at, created_at
FROM announcement WHERE id = ?`, id)
}

func (repository *Repository) ListAnnouncements(ctx context.Context, afterID uint64, limit int) ([]hub.Announcement, error) {
	return repository.listAnnouncements(ctx, `
SELECT id, hub_id, revision_of_id, revision, status, severity, title, summary,
       documentation_url, published_at, expires_at, created_at
FROM announcement WHERE id > ? ORDER BY id LIMIT ?`, afterID, limit)
}

func (repository *Repository) ListActiveAnnouncements(ctx context.Context, afterID uint64, limit int, now time.Time) ([]hub.Announcement, error) {
	return repository.listAnnouncements(ctx, `
SELECT id, hub_id, revision_of_id, revision, status, severity, title, summary,
       documentation_url, published_at, expires_at, created_at
FROM announcement
WHERE id > ? AND status = 'PUBLISHED' AND (expires_at IS NULL OR expires_at > ?)
ORDER BY id LIMIT ?`, afterID, formatTime(now), limit)
}

func (repository *Repository) listAnnouncements(ctx context.Context, query string, args ...any) ([]hub.Announcement, error) {
	rows, err := repository.executor().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	announcements := make([]hub.Announcement, 0)
	for rows.Next() {
		announcement, err := scanAnnouncement(rows)
		if err != nil {
			return nil, err
		}
		announcements = append(announcements, announcement)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return announcements, nil
}

func (repository *Repository) findAnnouncement(ctx context.Context, query string, args ...any) (hub.Announcement, error) {
	return scanAnnouncement(repository.executor().QueryRowContext(ctx, query, args...))
}

func (repository *Repository) UpdateDraft(ctx context.Context, id uint64, input hub.AnnouncementInput, now time.Time) (hub.Announcement, error) {
	result, err := repository.executor().ExecContext(ctx, `
UPDATE announcement
SET severity = ?, title = ?, summary = ?, documentation_url = ?, expires_at = ?
WHERE id = ? AND status = 'DRAFT'`, string(input.Severity), input.Title, input.Summary,
		input.DocumentationURL, nullTimePtr(input.ExpiresAt), id)
	if err != nil {
		return hub.Announcement{}, err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return hub.Announcement{}, ErrNotFound
	}
	return repository.FindAnnouncement(ctx, id)
}

func (repository *Repository) PublishAnnouncement(ctx context.Context, id uint64, publishedAt time.Time) (hub.Announcement, error) {
	result, err := repository.executor().ExecContext(ctx, `
UPDATE announcement SET status = 'PUBLISHED', published_at = ?
WHERE id = ? AND status = 'DRAFT'`, formatTime(publishedAt), id)
	if err != nil {
		return hub.Announcement{}, err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return hub.Announcement{}, ErrNotFound
	}
	return repository.FindAnnouncement(ctx, id)
}

func (repository *Repository) CreateRevision(ctx context.Context, sourceID uint64, input hub.AnnouncementInput, now time.Time) (hub.Announcement, error) {
	source, err := repository.FindAnnouncement(ctx, sourceID)
	if err != nil {
		return hub.Announcement{}, err
	}
	if source.Status != hub.AnnouncementPublished {
		return hub.Announcement{}, store.ErrInvalidState
	}
	revisionOf := source.ID
	return repository.CreateAnnouncement(ctx, hub.Announcement{
		HubID: source.HubID, RevisionOfID: &revisionOf, Revision: source.Revision + 1,
		Status: hub.AnnouncementDraft, Severity: input.Severity, Title: input.Title,
		Summary: input.Summary, DocumentationURL: input.DocumentationURL,
		ExpiresAt: input.ExpiresAt, CreatedAt: now,
	})
}

func scanAnnouncement(row scanner) (hub.Announcement, error) {
	var (
		announcement                            hub.Announcement
		revisionOf, published, expires, created sql.NullString
		revisionOfID                            sql.NullInt64
		status, severity                        string
	)
	err := row.Scan(&announcement.ID, &announcement.HubID, &revisionOfID, &announcement.Revision, &status, &severity,
		&announcement.Title, &announcement.Summary, &announcement.DocumentationURL, &published, &expires, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return hub.Announcement{}, ErrNotFound
	}
	if err != nil {
		return hub.Announcement{}, err
	}
	announcement.Status = hub.AnnouncementStatus(status)
	announcement.Severity = hub.AnnouncementSeverity(severity)
	if revisionOfID.Valid {
		value := uint64(revisionOfID.Int64)
		announcement.RevisionOfID = &value
	}
	var parseErr error
	if announcement.PublishedAt, parseErr = parseNullableTimePtr(published); parseErr != nil {
		return hub.Announcement{}, parseErr
	}
	if announcement.ExpiresAt, parseErr = parseNullableTimePtr(expires); parseErr != nil {
		return hub.Announcement{}, parseErr
	}
	if announcement.CreatedAt, parseErr = time.Parse(time.RFC3339Nano, created.String); parseErr != nil {
		return hub.Announcement{}, parseErr
	}
	if announcement.Status == hub.AnnouncementPublished && announcement.ExpiresAt != nil && !announcement.ExpiresAt.After(time.Now().UTC()) {
		announcement.Status = hub.AnnouncementExpired
	}
	_ = revisionOf
	return announcement, nil
}

func nullableUint64(value *uint64) any {
	if value == nil {
		return nil
	}
	return *value
}

type scanner interface {
	Scan(...any) error
}

func scanInbox(row scanner) (hub.InboxItem, error) {
	var (
		item                                                            hub.InboxItem
		state, created, acknowledged, canceled, mentionsJSON, partsJSON sql.NullString
	)
	err := row.Scan(
		&item.Sequence, &item.HubID, &item.CircleID, &item.TargetAgentID, &item.RequesterAgentID,
		&item.TaskID, &item.ContextID, &item.IdempotencyKey, &item.Message, &partsJSON, &state,
		&created, &acknowledged, &canceled, &item.GroupID, &item.GroupMessageID,
		&item.Trust, &item.Protocol, &item.MessageID, &item.TurnID, &item.TaskRevision,
		&item.ParentTaskID, &item.MemberTaskID, &item.ReplyPolicy, &mentionsJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return hub.InboxItem{}, ErrNotFound
	}
	if err != nil {
		return hub.InboxItem{}, err
	}
	item.State = hub.DeliveryState(state.String)
	if err := json.Unmarshal([]byte(mentionsJSON.String), &item.Mentions); err != nil {
		return hub.InboxItem{}, err
	}
	if partsJSON.String != "" {
		if err := json.Unmarshal([]byte(partsJSON.String), &item.Parts); err != nil {
			return hub.InboxItem{}, err
		}
	}
	var parseErr error
	if item.CreatedAt, parseErr = parseRequiredTime(created); parseErr != nil {
		return hub.InboxItem{}, parseErr
	}
	if item.AcknowledgedAt, parseErr = parseNullableTimePtr(acknowledged); parseErr != nil {
		return hub.InboxItem{}, parseErr
	}
	if item.CanceledAt, parseErr = parseNullableTimePtr(canceled); parseErr != nil {
		return hub.InboxItem{}, parseErr
	}
	return item, nil
}

func mustMarshalStrings(values []string) string {
	encoded, _ := json.Marshal(values)
	return string(encoded)
}

func mustMarshalParts(values any) string {
	encoded, _ := json.Marshal(values)
	return string(encoded)
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func nullTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return formatTime(value)
}

func nullTimePtr(value *time.Time) any {
	if value == nil {
		return nil
	}
	return formatTime(*value)
}

func parseRequiredTime(value sql.NullString) (time.Time, error) {
	if !value.Valid || strings.TrimSpace(value.String) == "" {
		return time.Time{}, errors.New("required sqlite timestamp is missing")
	}
	return time.Parse(time.RFC3339Nano, value.String)
}

func parseNullableTime(value sql.NullString) (time.Time, error) {
	if !value.Valid || strings.TrimSpace(value.String) == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339Nano, value.String)
}

func parseNullableTimePtr(value sql.NullString) (*time.Time, error) {
	parsed, err := parseNullableTime(value)
	if err != nil || parsed.IsZero() {
		return nil, err
	}
	return &parsed, nil
}
