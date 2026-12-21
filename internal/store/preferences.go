package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// MaxPreferencesBytes caps the stored preference document per user.
const MaxPreferencesBytes = 32 * 1024

// GetUserPreferences returns the user's preference JSON document ("{}" when none is stored).
func (s *Store) GetUserPreferences(ctx context.Context, userID string) (string, error) {
	var data string
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT data FROM user_preferences WHERE user_id = ?`), userID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return "{}", nil
	}
	if err != nil {
		return "", err
	}
	return data, nil
}

// SetUserPreferences replaces the user's preference JSON document.
func (s *Store) SetUserPreferences(ctx context.Context, userID, data string) error {
	now := formatTime(time.Now().UTC())
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO user_preferences (user_id, data, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE
		SET data = excluded.data, updated_at = excluded.updated_at
	`), userID, data, now)
	return err
}
