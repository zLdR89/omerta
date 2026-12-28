package store

import "context"

// ImportedAccount is an account of an import source. It may have moved to another workspace.
type ImportedAccount struct{ ID, WorkspaceID string }

// ImportedAccounts returns the accounts of an import source by their external id.
func (s *Store) ImportedAccounts(ctx context.Context, connectionID string) (map[string]ImportedAccount, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`SELECT external_id, id, workspace_id FROM accounts WHERE connection_id = ?`), connectionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]ImportedAccount{}
	for rows.Next() {
		var ext string
		var a ImportedAccount
		if err := rows.Scan(&ext, &a.ID, &a.WorkspaceID); err != nil {
			return nil, err
		}
		out[ext] = a
	}
	return out, rows.Err()
}

// ImportedBookings also returns the fingerprints of the source's bookings; the value says
// whether an import may still add a category.
func (s *Store) ImportedBookings(ctx context.Context, connectionID string) (map[string]ImportedAccount, map[string]bool, error) {
	accounts, err := s.ImportedAccounts(ctx, connectionID)
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT t.dedup_hash, CASE WHEN t.category_id IS NULL AND t.category_source <> 'user' THEN 1 ELSE 0 END
		FROM transactions t JOIN accounts a ON a.id = t.account_id
		WHERE a.connection_id = ?
	`), connectionID)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = rows.Close() }()
	known := map[string]bool{}
	for rows.Next() {
		var hash string
		var open int
		if err := rows.Scan(&hash, &open); err != nil {
			return nil, nil, err
		}
		known[hash] = open == 1
	}
	return accounts, known, rows.Err()
}
