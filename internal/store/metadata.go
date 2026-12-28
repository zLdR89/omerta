package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// GetMetadata retrieves an instance-level metadata value by key.
func (s *Store) GetMetadata(ctx context.Context, key string) (string, error) {
	var val string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT value FROM instance_metadata WHERE key = ?
	`), strings.TrimSpace(key)).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return val, nil
}

// SetMetadata upserts an instance-level metadata key-value pair.
func (s *Store) SetMetadata(ctx context.Context, key, value string) error {
	now := formatTime(time.Now().UTC())
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO instance_metadata (key, value, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT (key) DO UPDATE
		SET value = excluded.value, updated_at = excluded.updated_at
	`), strings.TrimSpace(key), value, now)
	return err
}

// DeleteMetadata removes an instance-level metadata value; a missing key is no error.
func (s *Store) DeleteMetadata(ctx context.Context, key string) error {
	_, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM instance_metadata WHERE key = ?`), strings.TrimSpace(key))
	return err
}

// IsEmptyDatabase returns true when no user or financial records exist yet.
func (s *Store) IsEmptyDatabase(ctx context.Context) (bool, error) {
	queries := []string{
		"SELECT COUNT(*) FROM users",
		"SELECT COUNT(*) FROM workspaces",
		"SELECT COUNT(*) FROM connections",
		"SELECT COUNT(*) FROM accounts",
		"SELECT COUNT(*) FROM transactions",
	}
	for _, q := range queries {
		var cnt int
		if err := s.db.QueryRowContext(ctx, q).Scan(&cnt); err != nil {
			return false, fmt.Errorf("check emptiness (%s): %w", q, err)
		}
		if cnt > 0 {
			return false, nil
		}
	}
	return true, nil
}

// ResetAllData deletes all application rows in foreign-key-safe order inside a transaction.
func (s *Store) ResetAllData(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin reset tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	statements := []string{
		"DELETE FROM ai_suggestions",
		"DELETE FROM view_transfer_decisions",
		"DELETE FROM combined_view_sources",
		"DELETE FROM combined_views",
		"DELETE FROM invite_accounts",
		"DELETE FROM invites",
		"DELETE FROM account_shares",
		"DELETE FROM holdings",
		"DELETE FROM securities",
		"DELETE FROM budgets",
		"DELETE FROM notification_deliveries",
		"DELETE FROM notification_channels",
		"DELETE FROM enable_banking_apps",
		"DELETE FROM oauth_states",
		"DELETE FROM sync_runs",
		"DELETE FROM api_tokens",
		"DELETE FROM audit_events",
		"DELETE FROM device_pairings",
		"DELETE FROM devices",
		"DELETE FROM rules",
		"DELETE FROM transactions",
		"DELETE FROM contracts",
		"DELETE FROM categories",
		"DELETE FROM accounts",
		"DELETE FROM persons",
		"DELETE FROM connections",
		"DELETE FROM workspace_members",
		"DELETE FROM workspaces",
		"DELETE FROM sessions",
		"DELETE FROM users",
		"DELETE FROM fx_rates",
		"DELETE FROM instance_metadata",
	}
	for _, stmt := range statements {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("reset database (%s): %w", stmt, err)
		}
	}
	return tx.Commit()
}

// ListActiveSessionsForUser returns all unexpired sessions for a given user ID.
func (s *Store) ListActiveSessionsForUser(ctx context.Context, userID string, now time.Time) ([]SessionSnapshot, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, user_id, token_hash, expires_at, created_at
		FROM sessions
		WHERE user_id = ? AND expires_at > ?
	`), userID, formatTime(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SessionSnapshot
	for rows.Next() {
		var snap SessionSnapshot
		var expStr, createdStr string
		if err := rows.Scan(&snap.ID, &snap.UserID, &snap.TokenHash, &expStr, &createdStr); err != nil {
			return nil, err
		}
		if snap.ExpiresAt, err = parseTime(expStr); err != nil {
			return nil, err
		}
		if snap.CreatedAt, err = parseTime(createdStr); err != nil {
			return nil, err
		}
		out = append(out, snap)
	}
	return out, rows.Err()
}

// SessionSnapshot holds raw session fields for preserving live demo sessions across scheduled resets.
type SessionSnapshot struct {
	ID        string
	UserID    string
	TokenHash string
	ExpiresAt time.Time
	CreatedAt time.Time
}

// RestoreSessionSnapshot re-inserts a preserved session snapshot after a demo reset.
func (s *Store) RestoreSessionSnapshot(ctx context.Context, snap SessionSnapshot) error {
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO sessions (id, user_id, token_hash, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO NOTHING
	`), snap.ID, snap.UserID, snap.TokenHash, formatTime(snap.ExpiresAt), formatTime(snap.CreatedAt))
	return err
}
