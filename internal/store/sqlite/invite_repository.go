package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/tbdavid2019/888a2a-lite/internal/hub"
	"github.com/tbdavid2019/888a2a-lite/internal/store"
)

func migrateCircleInvites(ctx context.Context, database *sql.DB) error {
	var applied int
	if err := database.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations WHERE version = 14").Scan(&applied); err != nil {
		return err
	}
	if applied > 0 {
		return nil
	}
	statements := []string{
		`CREATE TABLE IF NOT EXISTS circle_invite (
    hub_id TEXT NOT NULL,
    invite_id TEXT NOT NULL,
    circle_id TEXT NOT NULL,
    token_hash TEXT NOT NULL,
    label TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL,
    max_uses INTEGER NOT NULL DEFAULT 1 CHECK (max_uses >= 1),
    used_count INTEGER NOT NULL DEFAULT 0 CHECK (used_count >= 0),
    expires_at TEXT NOT NULL,
    created_at TEXT NOT NULL,
    used_at TEXT,
    used_by_agent_id TEXT NOT NULL DEFAULT '',
    revoked_at TEXT,
    PRIMARY KEY (hub_id, invite_id)
)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_circle_invite_token_hash ON circle_invite (hub_id, token_hash)`,
		`CREATE INDEX IF NOT EXISTS idx_circle_invite_circle ON circle_invite (hub_id, circle_id, created_at DESC)`,
		`INSERT INTO schema_migrations (version, applied_at) VALUES (14, CURRENT_TIMESTAMP)`,
	}
	for _, statement := range statements {
		if _, err := database.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("migrate circle invites schema: %w", err)
		}
	}
	return nil
}

func (repository *Repository) CreateCircleInvite(ctx context.Context, invite hub.CircleInvite) error {
	if invite.MaxUses <= 0 {
		invite.MaxUses = 1
	}
	_, err := repository.executor().ExecContext(ctx, `
INSERT INTO circle_invite (
    hub_id, invite_id, circle_id, token_hash, label, created_by,
    max_uses, used_count, expires_at, created_at, used_at, used_by_agent_id, revoked_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		invite.HubID, invite.InviteID, invite.CircleID, invite.TokenHash, invite.Label, invite.CreatedBy,
		invite.MaxUses, invite.UsedCount, formatTime(invite.ExpiresAt), formatTime(invite.CreatedAt),
		nullTimePtr(invite.UsedAt), invite.UsedByAgentID, nullTimePtr(invite.RevokedAt),
	)
	return err
}

func (repository *Repository) FindCircleInviteByTokenHash(ctx context.Context, tokenHash string) (hub.CircleInvite, error) {
	row := repository.executor().QueryRowContext(ctx, `
SELECT hub_id, invite_id, circle_id, token_hash, label, created_by,
       max_uses, used_count, expires_at, created_at, used_at, used_by_agent_id, revoked_at
FROM circle_invite
WHERE token_hash = ?`, tokenHash)
	return scanCircleInvite(row)
}

func (repository *Repository) ListCircleInvites(ctx context.Context, hubID, circleID string) ([]hub.CircleInvite, error) {
	rows, err := repository.executor().QueryContext(ctx, `
SELECT hub_id, invite_id, circle_id, token_hash, label, created_by,
       max_uses, used_count, expires_at, created_at, used_at, used_by_agent_id, revoked_at
FROM circle_invite
WHERE hub_id = ? AND circle_id = ?
ORDER BY created_at DESC, invite_id DESC
LIMIT 100`, hubID, circleID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	invites := make([]hub.CircleInvite, 0)
	for rows.Next() {
		invite, err := scanCircleInvite(rows)
		if err != nil {
			return nil, err
		}
		invites = append(invites, invite)
	}
	return invites, rows.Err()
}

func (repository *Repository) CountActiveCircleInvites(ctx context.Context, hubID, circleID string, now time.Time) (int, error) {
	var count int
	err := repository.executor().QueryRowContext(ctx, `
SELECT COUNT(*)
FROM circle_invite
WHERE hub_id = ? AND circle_id = ? AND revoked_at IS NULL AND used_count < max_uses AND expires_at > ?`,
		hubID, circleID, formatTime(now)).Scan(&count)
	return count, err
}

func (repository *Repository) ConsumeCircleInvite(ctx context.Context, hubID, tokenHash, agentID string, now time.Time) (hub.CircleInvite, error) {
	var consumed hub.CircleInvite
	err := repository.withTransaction(ctx, func(tx *Repository) error {
		row := tx.executor().QueryRowContext(ctx, `
SELECT hub_id, invite_id, circle_id, token_hash, label, created_by,
       max_uses, used_count, expires_at, created_at, used_at, used_by_agent_id, revoked_at
FROM circle_invite
WHERE hub_id = ? AND token_hash = ?`, hubID, tokenHash)
		invite, err := scanCircleInvite(row)
		if err != nil {
			return err
		}
		if invite.RevokedAt != nil || !now.Before(invite.ExpiresAt) || invite.UsedCount >= invite.MaxUses {
			return store.ErrInvalidState
		}
		res, err := tx.executor().ExecContext(ctx, `
UPDATE circle_invite
SET used_count = used_count + 1, used_at = ?, used_by_agent_id = ?
WHERE hub_id = ? AND invite_id = ? AND revoked_at IS NULL AND used_count < max_uses AND expires_at > ?`,
			formatTime(now), agentID, hubID, invite.InviteID, formatTime(now))
		if err != nil {
			return err
		}
		if affected, _ := res.RowsAffected(); affected != 1 {
			return store.ErrInvalidState
		}
		invite.UsedCount++
		usedAt := now.UTC()
		invite.UsedAt = &usedAt
		invite.UsedByAgentID = agentID
		invite.State = invite.EffectiveState(now)
		consumed = invite
		return nil
	})
	return consumed, err
}

func (repository *Repository) RevokeCircleInvite(ctx context.Context, hubID, circleID, inviteID string, now time.Time) error {
	res, err := repository.executor().ExecContext(ctx, `
UPDATE circle_invite
SET revoked_at = ?
WHERE hub_id = ? AND circle_id = ? AND invite_id = ? AND revoked_at IS NULL`,
		formatTime(now), hubID, circleID, inviteID)
	if err != nil {
		return err
	}
	if affected, _ := res.RowsAffected(); affected != 1 {
		return ErrNotFound
	}
	return nil
}

func scanCircleInvite(scanner interface{ Scan(...any) error }) (hub.CircleInvite, error) {
	var (
		invite             hub.CircleInvite
		expiresAt, created string
		usedAt, revokedAt  sql.NullString
	)
	err := scanner.Scan(
		&invite.HubID, &invite.InviteID, &invite.CircleID, &invite.TokenHash, &invite.Label, &invite.CreatedBy,
		&invite.MaxUses, &invite.UsedCount, &expiresAt, &created, &usedAt, &invite.UsedByAgentID, &revokedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return hub.CircleInvite{}, ErrNotFound
	}
	if err != nil {
		return hub.CircleInvite{}, err
	}
	if invite.ExpiresAt, err = parseRequiredTime(sql.NullString{String: expiresAt, Valid: true}); err != nil {
		return hub.CircleInvite{}, err
	}
	if invite.CreatedAt, err = parseRequiredTime(sql.NullString{String: created, Valid: true}); err != nil {
		return hub.CircleInvite{}, err
	}
	if usedAt.Valid {
		parsed, parseErr := time.Parse(time.RFC3339Nano, usedAt.String)
		if parseErr != nil {
			return hub.CircleInvite{}, fmt.Errorf("parse invite used_at: %w", parseErr)
		}
		invite.UsedAt = &parsed
	}
	if revokedAt.Valid {
		parsed, parseErr := time.Parse(time.RFC3339Nano, revokedAt.String)
		if parseErr != nil {
			return hub.CircleInvite{}, fmt.Errorf("parse invite revoked_at: %w", parseErr)
		}
		invite.RevokedAt = &parsed
	}
	return invite, nil
}
