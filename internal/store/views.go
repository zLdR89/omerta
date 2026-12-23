package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/zLdR89/omerta/internal/domain"
)

// ListCombinedViews returns the user's views, oldest first. SourceIDs are what the user
// picked; the caller decides which of them they may still see.
func (s *Store) ListCombinedViews(ctx context.Context, userID string) ([]domain.CombinedView, error) {
	return s.combinedViews(ctx, `v.user_id = ?`, userID)
}

// GetCombinedView returns one view of the user.
func (s *Store) GetCombinedView(ctx context.Context, userID, id string) (*domain.CombinedView, error) {
	list, err := s.combinedViews(ctx, `v.user_id = ? AND v.id = ?`, userID, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

func (s *Store) combinedViews(ctx context.Context, where string, args ...any) ([]domain.CombinedView, error) {
	// #nosec G202 -- where is one of the constants above
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT v.id, v.user_id, v.name, v.target_currency, v.is_start, v.created_at, v.updated_at, vs.workspace_id
		FROM combined_views v
		LEFT JOIN combined_view_sources vs ON vs.view_id = v.id
		WHERE `+where+`
		ORDER BY v.created_at, v.id, vs.sort_order, vs.workspace_id
	`), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.CombinedView{}
	for rows.Next() {
		var v domain.CombinedView
		var created, updated string
		var source sql.NullString
		if err := rows.Scan(&v.ID, &v.UserID, &v.Name, &v.TargetCurrency, &v.Start, &created, &updated, &source); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ID != v.ID {
			if v.CreatedAt, err = parseTime(created); err != nil {
				return nil, err
			}
			if v.UpdatedAt, err = parseTime(updated); err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		if source.Valid {
			last := &out[len(out)-1]
			last.SourceIDs = append(last.SourceIDs, source.String)
		}
	}
	return out, rows.Err()
}

// SaveCombinedView creates the view (never saved, so without CreatedAt) or replaces the
// user's existing one.
// At most one view per user is the start view.
func (s *Store) SaveCombinedView(ctx context.Context, v *domain.CombinedView) error {
	now := time.Now().UTC()
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if v.Start {
			if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE combined_views SET is_start = FALSE WHERE user_id = ?`), v.UserID); err != nil {
				return err
			}
		}
		v.UpdatedAt = now
		if v.CreatedAt.IsZero() {
			if v.ID == "" {
				v.ID = uuid.NewString()
			}
			v.CreatedAt = now
			if _, err := tx.ExecContext(ctx, s.rebind(`
				INSERT INTO combined_views (id, user_id, name, target_currency, is_start, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?)
			`), v.ID, v.UserID, v.Name, v.TargetCurrency, v.Start, formatTime(now), formatTime(now)); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, s.rebind(`
				UPDATE combined_views SET name = ?, target_currency = ?, is_start = ?, updated_at = ?
				WHERE id = ? AND user_id = ?
			`), v.Name, v.TargetCurrency, v.Start, formatTime(now), v.ID, v.UserID)
			if err := requireOneRow(res, err); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM combined_view_sources WHERE view_id = ?`), v.ID); err != nil {
				return err
			}
		}
		for i, id := range v.SourceIDs {
			if _, err := tx.ExecContext(ctx, s.rebind(`
				INSERT INTO combined_view_sources (view_id, workspace_id, sort_order) VALUES (?, ?, ?)
			`), v.ID, id, i); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteCombinedView removes a view of the user.
func (s *Store) DeleteCombinedView(ctx context.Context, userID, id string) error {
	return requireOneRow(s.db.ExecContext(ctx, s.rebind(`DELETE FROM combined_views WHERE id = ? AND user_id = ?`), id, userID))
}

// AccessibleSources returns what the user may see right now, by workspace id: a member all of
// a workspace, someone it shares accounts with only those.
func (s *Store) AccessibleSources(ctx context.Context, userID string) (map[string]domain.ViewSource, error) {
	out := map[string]domain.ViewSource{}
	shares, err := s.ListSharedEntries(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, e := range shares {
		out[e.ID] = domain.ViewSource{ID: e.ID, Kind: domain.SourceShare, SharedBy: e.SharedBy, Access: e.Access, DefaultCurrency: e.DefaultCurrency}
	}
	list, err := s.ListWorkspacesForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, w := range list { // membership wins over a share
		out[w.ID] = domain.ViewSource{ID: w.ID, Kind: domain.SourceWorkspace, Name: w.Name, WorkspaceKind: w.Kind, Access: w.Role, DefaultCurrency: w.DefaultCurrency}
	}
	return out, nil
}

// SourceContext returns ctx limited to what the user may read of the source, or ErrNotFound
// without any access. It reads the rights anew, so a change takes effect at once.
func (s *Store) SourceContext(ctx context.Context, workspaceID, userID string) (context.Context, error) {
	if _, err := s.GetWorkspaceMembership(ctx, workspaceID, userID); err == nil {
		return ctx, nil
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	sc, err := s.ShareScope(ctx, workspaceID, userID)
	if err != nil {
		return nil, err
	}
	return WithAccountScope(ctx, sc), nil
}
