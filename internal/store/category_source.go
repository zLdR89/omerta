package store

import (
	"context"
	"time"
)

// Values of transactions.category_source.
const (
	CategoryFromUser     = "user"
	CategoryFromImport   = "import"
	CategoryFromRule     = "rule"
	CategoryFromMerchant = "merchant"
)

// CategoryEvidence is what a booking says about the category of its merchant.
type CategoryEvidence struct {
	ID           string
	Counterparty string
	AmountMinor  int64
	CategoryID   string // empty: uncategorized
	Source       string
	SetAt        string
}

// ListCategoryEvidence returns all visible bookings of a workspace except internal transfers.
func (s *Store) ListCategoryEvidence(ctx context.Context, workspaceID string) ([]CategoryEvidence, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, counterparty_name, amount_minor, COALESCE(category_id, ''), category_source, category_set_at
		FROM transactions
		WHERE workspace_id = ? AND is_internal_transfer = FALSE
		  AND (duplicate_of IS NULL OR duplicate_state = 'suspect')
		ORDER BY booking_date, id
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []CategoryEvidence
	for rows.Next() {
		var e CategoryEvidence
		if err := rows.Scan(&e.ID, &e.Counterparty, &e.AmountMinor, &e.CategoryID, &e.Source, &e.SetAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// SetMerchantCategories stores derived categories (booking id -> category id). Bookings that got
// a category from anywhere else in the meantime stay as they are.
func (s *Store) SetMerchantCategories(ctx context.Context, workspaceID string, categories map[string]string) (int, error) {
	if len(categories) == 0 {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, s.rebind(`
		UPDATE transactions SET category_id = ?, category_source = 'merchant', category_set_at = ?, updated_at = ?
		WHERE workspace_id = ? AND id = ? AND ((category_id IS NULL AND category_source <> 'user') OR category_source = 'merchant')
	`))
	if err != nil {
		return 0, err
	}
	defer func() { _ = stmt.Close() }()
	now, changed := formatTime(time.Now().UTC()), 0
	for id, cat := range categories {
		res, err := stmt.ExecContext(ctx, cat, now, now, workspaceID, id)
		if err != nil {
			return 0, err
		}
		n, _ := res.RowsAffected()
		changed += int(n)
	}
	return changed, tx.Commit()
}

// InheritDuplicateCategories copies the category of hidden duplicates to visible bookings
// without one: a file import often brings categories for bookings a bank already delivered.
func (s *Store) InheritDuplicateCategories(ctx context.Context, workspaceID string) error {
	const from = `FROM transactions d WHERE d.duplicate_of = transactions.id AND d.duplicate_state <> 'suspect'
		AND d.workspace_id = transactions.workspace_id AND d.category_id IS NOT NULL`
	// #nosec G202 -- from is the constant above
	_, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE transactions
		SET category_id = (SELECT d.category_id `+from+` ORDER BY d.id LIMIT 1),
		    category_source = 'import', category_set_at = ?
		WHERE workspace_id = ? AND category_id IS NULL AND category_source <> 'user' AND EXISTS (SELECT 1 `+from+`)
	`), formatTime(time.Now().UTC()), workspaceID)
	return err
}
