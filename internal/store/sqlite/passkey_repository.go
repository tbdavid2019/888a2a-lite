package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/tbdavid2019/888a2a-lite/internal/hub"
)

func migrateAgentPasskeys(ctx context.Context, database *sql.DB) error {
	var applied int
	if err := database.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations WHERE version = 15").Scan(&applied); err != nil {
		return err
	}
	if applied > 0 {
		return nil
	}
	statements := []string{
		`CREATE TABLE IF NOT EXISTS agent_passkey (
    hub_id TEXT NOT NULL,
    credential_id TEXT NOT NULL,
    agent_id TEXT NOT NULL,
    circle_id TEXT NOT NULL,
    user_handle TEXT NOT NULL,
    public_key_spki TEXT NOT NULL,
    algorithm INTEGER NOT NULL,
    sign_count INTEGER NOT NULL DEFAULT 0,
    aaguid TEXT NOT NULL DEFAULT '',
    device_type TEXT NOT NULL DEFAULT 'singleDevice',
    backed_up INTEGER NOT NULL DEFAULT 0 CHECK (backed_up IN (0, 1)),
    transports_json TEXT NOT NULL DEFAULT '[]',
    label TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    last_used_at TEXT,
    PRIMARY KEY (hub_id, credential_id),
    FOREIGN KEY (hub_id, agent_id) REFERENCES agent (hub_id, agent_id) ON DELETE CASCADE
)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_passkey_agent ON agent_passkey (hub_id, agent_id, created_at DESC)`,
		`INSERT INTO schema_migrations (version, applied_at) VALUES (15, CURRENT_TIMESTAMP)`,
	}
	for _, statement := range statements {
		if _, err := database.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("migrate agent passkeys schema: %w", err)
		}
	}
	return nil
}

func (repository *Repository) CreatePasskey(ctx context.Context, pk hub.AgentPasskey) error {
	transportsJSON, err := json.Marshal(pk.Transports)
	if err != nil {
		return fmt.Errorf("marshal passkey transports: %w", err)
	}
	_, err = repository.executor().ExecContext(ctx, `
INSERT INTO agent_passkey (
    hub_id, credential_id, agent_id, circle_id, user_handle, public_key_spki,
    algorithm, sign_count, aaguid, device_type, backed_up, transports_json,
    label, created_at, last_used_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		pk.HubID, pk.CredentialID, pk.AgentID, pk.CircleID, pk.UserHandle, pk.PublicKeySPKI,
		pk.Algorithm, pk.SignCount, pk.AAGUID, pk.DeviceType, boolInt(pk.BackedUp), string(transportsJSON),
		pk.Label, formatTime(pk.CreatedAt), nullTimePtr(pk.LastUsedAt),
	)
	return err
}

func (repository *Repository) FindPasskey(ctx context.Context, hubID, credentialID string) (hub.AgentPasskey, error) {
	row := repository.executor().QueryRowContext(ctx, `
SELECT hub_id, credential_id, agent_id, circle_id, user_handle, public_key_spki,
       algorithm, sign_count, aaguid, device_type, backed_up, transports_json,
       label, created_at, last_used_at
FROM agent_passkey
WHERE hub_id = ? AND credential_id = ?`, hubID, credentialID)
	return scanAgentPasskey(row)
}

func (repository *Repository) ListPasskeysByAgent(ctx context.Context, hubID, agentID string) ([]hub.AgentPasskey, error) {
	rows, err := repository.executor().QueryContext(ctx, `
SELECT hub_id, credential_id, agent_id, circle_id, user_handle, public_key_spki,
       algorithm, sign_count, aaguid, device_type, backed_up, transports_json,
       label, created_at, last_used_at
FROM agent_passkey
WHERE hub_id = ? AND agent_id = ?
ORDER BY created_at DESC, credential_id DESC`, hubID, agentID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	passkeys := make([]hub.AgentPasskey, 0)
	for rows.Next() {
		pk, err := scanAgentPasskey(rows)
		if err != nil {
			return nil, err
		}
		passkeys = append(passkeys, pk)
	}
	return passkeys, rows.Err()
}

func (repository *Repository) UpdatePasskeyUsage(ctx context.Context, hubID, credentialID string, signCount uint32, backedUp bool, usedAt time.Time) error {
	res, err := repository.executor().ExecContext(ctx, `
UPDATE agent_passkey
SET sign_count = ?, backed_up = ?, last_used_at = ?
WHERE hub_id = ? AND credential_id = ?`,
		signCount, boolInt(backedUp), formatTime(usedAt), hubID, credentialID)
	if err != nil {
		return err
	}
	if affected, _ := res.RowsAffected(); affected != 1 {
		return ErrNotFound
	}
	return nil
}

func (repository *Repository) CompletePasskeyLogin(ctx context.Context, hubID, agentID, credentialID string, signCount uint32, backedUp bool, tokenHash string, now, expiresAt time.Time) error {
	return repository.withTransaction(ctx, func(tx *Repository) error {
		// Atomically ensure passkey still exists and sign_count advances if nonzero.
		res, err := tx.executor().ExecContext(ctx, `
UPDATE agent_passkey
SET sign_count = ?, backed_up = ?, last_used_at = ?
WHERE hub_id = ? AND agent_id = ? AND credential_id = ?
  AND ((sign_count = 0 AND ? = 0) OR ? > sign_count)`,
			signCount, boolInt(backedUp), formatTime(now), hubID, agentID, credentialID, signCount, signCount)
		if err != nil {
			return err
		}
		if affected, _ := res.RowsAffected(); affected != 1 {
			var exists int
			if checkErr := tx.executor().QueryRowContext(ctx, `
SELECT COUNT(*) FROM agent_passkey WHERE hub_id = ? AND agent_id = ? AND credential_id = ?`,
				hubID, agentID, credentialID).Scan(&exists); checkErr == nil && exists > 0 {
				// Credential still exists, meaning a concurrent assertion advanced sign_count first;
				// return store.ErrInvalidState rather than ErrNotFound so HTTP does not treat it as 404 unknown credential.
				return store.ErrInvalidState
			}
			return ErrNotFound
		}
		// Renew agent expiry if needed so passkey login never returns a token for an expired agent.
		agentRes, err := tx.executor().ExecContext(ctx, `
UPDATE agent
SET expires_at = CASE WHEN expires_at < ? THEN ? ELSE expires_at END,
    last_seen_at = ?,
    state = 'ONLINE'
WHERE hub_id = ? AND agent_id = ? AND revoked_at IS NULL`,
			formatTime(expiresAt), formatTime(expiresAt), formatTime(now), hubID, agentID)
		if err != nil {
			return err
		}
		if affected, _ := agentRes.RowsAffected(); affected != 1 {
			return ErrNotFound
		}
		if err := tx.CreateSessionToken(ctx, hubID, agentID, credentialID, tokenHash, now, expiresAt); err != nil {
			return err
		}
		return nil
	})
}

func (repository *Repository) DeletePasskey(ctx context.Context, hubID, agentID, credentialID string, revokedAt time.Time) error {
	return repository.withTransaction(ctx, func(tx *Repository) error {
		res, err := tx.executor().ExecContext(ctx, `
DELETE FROM agent_passkey
WHERE hub_id = ? AND agent_id = ? AND credential_id = ?`, hubID, agentID, credentialID)
		if err != nil {
			return err
		}
		if affected, _ := res.RowsAffected(); affected != 1 {
			var exists int
			if checkErr := tx.executor().QueryRowContext(ctx, `
SELECT COUNT(*) FROM agent_passkey WHERE hub_id = ? AND agent_id = ? AND credential_id = ?`,
				hubID, agentID, credentialID).Scan(&exists); checkErr == nil && exists > 0 {
				// Credential still exists, meaning a concurrent assertion advanced sign_count first;
				// return store.ErrInvalidState rather than ErrNotFound so HTTP does not treat it as 404 unknown credential.
				return store.ErrInvalidState
			}
			return ErrNotFound
		}
		return tx.RevokeSessionTokensByPasskey(ctx, hubID, credentialID, revokedAt)
	})
}

func migrateAgentSessionTokens(ctx context.Context, database *sql.DB) error {
	var applied int
	if err := database.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations WHERE version = 16").Scan(&applied); err != nil {
		return err
	}
	if applied > 0 {
		return nil
	}
	statements := []string{
		`CREATE TABLE IF NOT EXISTS agent_session_token (
    hub_id TEXT NOT NULL,
    token_hash TEXT NOT NULL,
    agent_id TEXT NOT NULL,
    credential_id TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    revoked_at TEXT,
    PRIMARY KEY (hub_id, token_hash),
    FOREIGN KEY (hub_id, agent_id) REFERENCES agent (hub_id, agent_id) ON DELETE CASCADE
)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_session_token_agent ON agent_session_token (hub_id, agent_id, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_session_token_cred ON agent_session_token (hub_id, credential_id)`,
		`INSERT INTO schema_migrations (version, applied_at) VALUES (16, CURRENT_TIMESTAMP)`,
	}
	for _, statement := range statements {
		if _, err := database.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("migrate agent session tokens schema: %w", err)
		}
	}
	return nil
}

func (repository *Repository) CreateSessionToken(ctx context.Context, hubID, agentID, credentialID, tokenHash string, now, expiresAt time.Time) error {
	return repository.withTransaction(ctx, func(tx *Repository) error {
		_, err := tx.executor().ExecContext(ctx, `
INSERT INTO agent_session_token (hub_id, token_hash, agent_id, credential_id, created_at, expires_at, revoked_at)
VALUES (?, ?, ?, ?, ?, ?, NULL)`,
			hubID, tokenHash, agentID, credentialID, formatTime(now), formatTime(expiresAt))
		if err != nil {
			return err
		}
		// Keep at most 32 active device sessions per agent (evict oldest beyond cap).
		_, _ = tx.executor().ExecContext(ctx, `
DELETE FROM agent_session_token
WHERE hub_id = ? AND agent_id = ? AND token_hash NOT IN (
    SELECT token_hash FROM agent_session_token
    WHERE hub_id = ? AND agent_id = ? AND revoked_at IS NULL
    ORDER BY created_at DESC
    LIMIT 32
)`, hubID, agentID, hubID, agentID)
		return nil
	})
}

func (repository *Repository) RevokeSessionTokensByPasskey(ctx context.Context, hubID, credentialID string, revokedAt time.Time) error {
	_, err := repository.executor().ExecContext(ctx, `
UPDATE agent_session_token
SET revoked_at = ?
WHERE hub_id = ? AND credential_id = ? AND revoked_at IS NULL`,
		formatTime(revokedAt), hubID, credentialID)
	return err
}

func (repository *Repository) hasValidSessionToken(ctx context.Context, agentID, token string, now time.Time) bool {
	var count int
	err := repository.executor().QueryRowContext(ctx, `
SELECT COUNT(*)
FROM agent_session_token
WHERE agent_id = ? AND token_hash = ? AND revoked_at IS NULL AND expires_at > ?`,
		agentID, hub.HashToken(token), formatTime(now)).Scan(&count)
	return err == nil && count > 0
}

func (repository *Repository) findAgentIDBySessionToken(ctx context.Context, token string, now time.Time) (string, error) {
	var agentID string
	err := repository.executor().QueryRowContext(ctx, `
SELECT agent_id
FROM agent_session_token
WHERE token_hash = ? AND revoked_at IS NULL AND expires_at > ?`,
		hub.HashToken(token), formatTime(now)).Scan(&agentID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return agentID, err
}

func scanAgentPasskey(scanner interface{ Scan(...any) error }) (hub.AgentPasskey, error) {
	var (
		pk             hub.AgentPasskey
		backedUp       int
		transportsJSON string
		createdAt      string
		lastUsedAt     sql.NullString
	)
	err := scanner.Scan(
		&pk.HubID, &pk.CredentialID, &pk.AgentID, &pk.CircleID, &pk.UserHandle, &pk.PublicKeySPKI,
		&pk.Algorithm, &pk.SignCount, &pk.AAGUID, &pk.DeviceType, &backedUp, &transportsJSON,
		&pk.Label, &createdAt, &lastUsedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return hub.AgentPasskey{}, ErrNotFound
	}
	if err != nil {
		return hub.AgentPasskey{}, err
	}
	pk.BackedUp = backedUp != 0
	if transportsJSON != "" {
		if err := json.Unmarshal([]byte(transportsJSON), &pk.Transports); err != nil {
			return hub.AgentPasskey{}, fmt.Errorf("unmarshal passkey transports: %w", err)
		}
	}
	if pk.CreatedAt, err = parseRequiredTime(sql.NullString{String: createdAt, Valid: true}); err != nil {
		return hub.AgentPasskey{}, err
	}
	if lastUsedAt.Valid {
		parsed, parseErr := time.Parse(time.RFC3339Nano, lastUsedAt.String)
		if parseErr != nil {
			return hub.AgentPasskey{}, fmt.Errorf("parse passkey last_used_at: %w", parseErr)
		}
		pk.LastUsedAt = &parsed
	}
	return pk, nil
}
