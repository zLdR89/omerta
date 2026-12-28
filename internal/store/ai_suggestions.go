package store

import (
	"context"
	"database/sql"
	"time"
)

// ListAISuggestions returns the merchants an automatic run asked about: merchant key -> category
// id, empty if the model had no clear answer.
func (s *Store) ListAISuggestions(ctx context.Context, workspaceID string) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT merchant_key, COALESCE(category_id, '') FROM ai_suggestions WHERE workspace_id = ?
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]string{}
	for rows.Next() {
		var key, category string
		if err := rows.Scan(&key, &category); err != nil {
			return nil, err
		}
		out[key] = category
	}
	return out, rows.Err()
}

// SaveAISuggestion remembers the answer for a merchant. It changes no booking.
func (s *Store) SaveAISuggestion(ctx context.Context, workspaceID, merchantKey, categoryID string) error {
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO ai_suggestions (workspace_id, merchant_key, category_id, created_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT (workspace_id, merchant_key) DO UPDATE SET category_id = excluded.category_id, created_at = excluded.created_at
	`), workspaceID, merchantKey, sql.NullString{String: categoryID, Valid: categoryID != ""}, formatTime(time.Now().UTC()))
	return err
}

// ListCounterpartyNames returns every counterparty name of a workspace once.
func (s *Store) ListCounterpartyNames(ctx context.Context, workspaceID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT DISTINCT counterparty_name FROM transactions WHERE workspace_id = ? AND counterparty_name <> ''
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
