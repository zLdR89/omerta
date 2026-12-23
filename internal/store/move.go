package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zLdR89/omerta/internal/domain"
)

// Moving accounts between workspaces (plan 18). Bookings keep their categories by name;
// everything else that belongs to the old workspace (persons, contracts, shares, links)
// stays there. A preview runs the same plan and writes nothing.

// transferWindow is how far apart the two sides of an internal transfer may be booked.
const transferWindow = 3 * 24 * time.Hour

// MoveConnectionToWorkspace atomically moves a connection with its accounts and bookings from
// srcWorkspaceID to dstWorkspaceID and re-encrypts config and raw payloads for the new
// workspace. With dryRun nothing is written.
func (s *Store) MoveConnectionToWorkspace(
	ctx context.Context,
	srcWorkspaceID, connectionID, dstWorkspaceID string,
	reencrypt ReencryptFunc,
	dryRun bool,
) (*domain.MoveResult, error) {
	return s.moveAccounts(ctx, srcWorkspaceID, dstWorkspaceID, reencrypt, dryRun,
		func(tx *sql.Tx) ([]string, *moveConn, error) {
			conn, err := s.connectionForMove(ctx, tx, connectionID)
			if err != nil {
				return nil, nil, err
			}
			if conn.workspaceID != srcWorkspaceID {
				return nil, nil, ErrNotFound
			}
			ids, err := queryStrings(ctx, tx, s.rebind(`
				SELECT id FROM accounts WHERE workspace_id = ? AND connection_id = ? ORDER BY id
			`), srcWorkspaceID, connectionID)
			return ids, conn, err
		})
}

// MoveAccountToWorkspace moves one account with its bookings into dstWorkspaceID without
// cloning its bank connection. The connection follows once none of its accounts is left in
// the source workspace; one that lives in a third workspace always stays there.
// With dryRun nothing is written.
func (s *Store) MoveAccountToWorkspace(
	ctx context.Context,
	srcWorkspaceID, accountID, dstWorkspaceID string,
	reencrypt ReencryptFunc,
	dryRun bool,
) (*domain.MoveResult, error) {
	return s.moveAccounts(ctx, srcWorkspaceID, dstWorkspaceID, reencrypt, dryRun,
		func(tx *sql.Tx) ([]string, *moveConn, error) {
			var connID string
			err := tx.QueryRowContext(ctx, s.rebind(`
				SELECT connection_id FROM accounts WHERE workspace_id = ? AND id = ?
			`), srcWorkspaceID, accountID).Scan(&connID)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, nil, ErrNotFound
			}
			if err != nil {
				return nil, nil, err
			}
			conn, err := s.connectionForMove(ctx, tx, connID)
			if err != nil {
				return nil, nil, err
			}
			var remaining int
			if err := tx.QueryRowContext(ctx, s.rebind(`
				SELECT COUNT(*) FROM accounts WHERE connection_id = ? AND workspace_id = ? AND id <> ?
			`), connID, srcWorkspaceID, accountID).Scan(&remaining); err != nil {
				return nil, nil, err
			}
			if conn.workspaceID != srcWorkspaceID || remaining > 0 {
				conn = nil
			}
			return []string{accountID}, conn, nil
		})
}

// moveConn is a connection that moves along.
type moveConn struct {
	id, workspaceID, encryptedConfig string
}

func (s *Store) connectionForMove(ctx context.Context, tx *sql.Tx, id string) (*moveConn, error) {
	c := moveConn{id: id}
	err := tx.QueryRowContext(ctx, s.rebind(`
		SELECT workspace_id, encrypted_config FROM connections WHERE id = ?
	`), id).Scan(&c.workspaceID, &c.encryptedConfig)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &c, err
}

// moveTx is the part of a booking a move looks at.
type moveTx struct {
	id, accountID, currency, categoryID, duplicateOf, raw string
	amount                                                int64
	date                                                  time.Time
	contract, person, transfer, moving                    bool
}

func (s *Store) moveAccounts(
	ctx context.Context,
	src, dst string,
	reencrypt ReencryptFunc,
	dryRun bool,
	pick func(tx *sql.Tx) ([]string, *moveConn, error),
) (*domain.MoveResult, error) {
	if src == dst {
		return nil, errors.New("source and target workspace must be different")
	}
	var res *domain.MoveResult
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		locks := []string{src, dst}
		sort.Strings(locks) // one order for all moves, so two of them cannot block each other
		for _, id := range locks {
			if err := s.lockWorkspace(ctx, tx, id); err != nil {
				return err
			}
		}
		accountIDs, conn, err := pick(tx)
		if err != nil {
			return err
		}
		txs, err := s.moveTransactions(ctx, tx, src, accountIDs)
		if err != nil {
			return err
		}
		cats, err := s.planCategories(ctx, tx, src, dst, txs)
		if err != nil {
			return err
		}
		reopened := splitTransfers(txs)

		res = &domain.MoveResult{
			DryRun:            dryRun,
			Accounts:          len(accountIDs),
			CategoriesMatched: cats.matched,
			CategoriesCreated: cats.createdNames(),
			TransfersReopened: len(reopened),
			ConnectionMoved:   conn != nil,
		}
		for _, t := range txs {
			if !t.moving {
				continue
			}
			res.Transactions++
			if cats.target[t.categoryID] != "" {
				res.Categorized++
			}
			if t.contract {
				res.ContractsCleared++
			}
			if t.person {
				res.PersonsCleared++
			}
		}
		if err := s.countMoveSideEffects(ctx, tx, src, accountIDs, res); err != nil {
			return err
		}
		if dryRun {
			return nil
		}
		return s.applyMove(ctx, tx, src, dst, accountIDs, conn, txs, cats, reopened, reencrypt)
	})
	if err != nil || dryRun {
		return res, err
	}
	return res, s.RefreshLinks(ctx, src, dst)
}

// moveTransactions loads the bookings of the source workspace a move has to look at: those
// that move and the internal transfers that stay.
func (s *Store) moveTransactions(ctx context.Context, tx *sql.Tx, src string, accountIDs []string) ([]moveTx, error) {
	rows, err := tx.QueryContext(ctx, s.rebind(`
		SELECT id, account_id, currency, COALESCE(category_id, ''), COALESCE(duplicate_of, ''),
		       raw_payload_encrypted, amount_minor, booking_date,
		       contract_id IS NOT NULL, person_id IS NOT NULL, is_internal_transfer
		FROM transactions WHERE workspace_id = ? ORDER BY booking_date, id
	`), src)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []moveTx
	for rows.Next() {
		var t moveTx
		var date string
		if err := rows.Scan(&t.id, &t.accountID, &t.currency, &t.categoryID, &t.duplicateOf,
			&t.raw, &t.amount, &date, &t.contract, &t.person, &t.transfer); err != nil {
			return nil, err
		}
		if t.date, err = parseTime(date); err != nil {
			return nil, err
		}
		t.moving = slices.Contains(accountIDs, t.accountID)
		if t.moving || t.transfer {
			out = append(out, t)
		}
	}
	return out, rows.Err()
}

// splitTransfers returns the ids of internal transfers whose two sides end up in different
// workspaces: they count as income and spending again. Nothing records why a booking is
// marked, so the other side is found by amount, currency and date. Pairs that stay together
// are matched first; a mark without any other side is the user's own and stays.
func splitTransfers(txs []moveTx) []string {
	type edge struct {
		a, b  int
		cross bool
		diff  time.Duration
	}
	type key struct {
		currency string
		amount   int64
	}
	byAmount := map[key][]int{}
	byID := map[string]int{}
	for i, t := range txs {
		byID[t.id] = i
		if t.transfer && t.amount != 0 {
			k := key{t.currency, t.amount}
			byAmount[k] = append(byAmount[k], i)
		}
	}
	var edges []edge
	for i, t := range txs {
		if !t.transfer || t.amount <= 0 {
			continue
		}
		for _, j := range byAmount[key{t.currency, -t.amount}] {
			diff := t.date.Sub(txs[j].date).Abs()
			if txs[j].accountID != t.accountID && diff <= transferWindow {
				edges = append(edges, edge{i, j, t.moving != txs[j].moving, diff})
			}
		}
	}
	sort.SliceStable(edges, func(i, j int) bool {
		if edges[i].cross != edges[j].cross {
			return !edges[i].cross
		}
		return edges[i].diff < edges[j].diff
	})
	paired := map[int]bool{}
	split := map[int]bool{}
	for _, e := range edges {
		if paired[e.a] || paired[e.b] {
			continue
		}
		paired[e.a], paired[e.b] = true, true
		if e.cross {
			split[e.a], split[e.b] = true, true
		}
	}
	// Two sources may hold the same booking. When they part and the other side stayed with
	// one copy, the other copy has lost it.
	for i, t := range txs {
		j, ok := byID[t.duplicateOf]
		if !ok || !t.transfer || !txs[j].transfer || t.moving == txs[j].moving {
			continue
		}
		if paired[i] && !paired[j] {
			split[j] = true
		}
		if paired[j] && !paired[i] {
			split[i] = true
		}
	}
	var out []string
	for i := range txs {
		if split[i] {
			out = append(out, txs[i].id)
		}
	}
	return out
}

// categoryPlan maps the categories of moving bookings to those of the target workspace.
type categoryPlan struct {
	target  map[string]string // source category id -> target category id
	matched []string
	created []domain.Category // parents before children
}

func (p *categoryPlan) createdNames() []string {
	names := make([]string, 0, len(p.created))
	for _, c := range p.created {
		names = append(names, c.Name)
	}
	return names
}

func categoryKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

func (s *Store) planCategories(ctx context.Context, tx *sql.Tx, src, dst string, txs []moveTx) (*categoryPlan, error) {
	srcCats, err := s.categoriesIn(ctx, tx, src)
	if err != nil {
		return nil, err
	}
	dstCats, err := s.categoriesIn(ctx, tx, dst)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]domain.Category, len(srcCats))
	for _, c := range srcCats {
		byID[c.ID] = c
	}
	inDst := make(map[string]string, len(dstCats))
	existing := map[string]bool{}
	for _, c := range dstCats {
		if _, dup := inDst[categoryKey(c.Name)]; !dup {
			inDst[categoryKey(c.Name)] = c.ID
		}
		existing[categoryKey(c.Name)] = true
	}
	p := &categoryPlan{target: map[string]string{}, matched: []string{}}

	// resolve finds or plans the target category; open guards against a parent loop.
	var resolve func(id string, open map[string]bool) string
	resolve = func(id string, open map[string]bool) string {
		if to, ok := p.target[id]; ok {
			return to
		}
		c, ok := byID[id]
		if !ok || open[id] {
			return ""
		}
		key := categoryKey(c.Name)
		if to, ok := inDst[key]; ok {
			p.target[id] = to
			return to
		}
		open[id] = true
		n := domain.Category{
			ID: uuid.NewString(), WorkspaceID: dst, Name: c.Name, Icon: c.Icon, Color: c.Color,
			IsSystem: c.IsSystem, CreatedAt: time.Now().UTC(),
		}
		if c.ParentID != nil {
			if parent := resolve(*c.ParentID, open); parent != "" {
				n.ParentID = &parent
			}
		}
		p.created = append(p.created, n)
		inDst[key] = n.ID
		p.target[id] = n.ID
		return n.ID
	}

	used := map[string]bool{}
	for _, t := range txs {
		if t.moving && t.categoryID != "" {
			used[t.categoryID] = true
		}
	}
	for _, c := range srcCats { // ordered by name, so the result is stable
		if !used[c.ID] {
			continue
		}
		if existing[categoryKey(c.Name)] {
			p.matched = append(p.matched, c.Name)
		}
		resolve(c.ID, map[string]bool{})
	}
	return p, nil
}

func (s *Store) categoriesIn(ctx context.Context, q querier, workspaceID string) ([]domain.Category, error) {
	rows, err := q.QueryContext(ctx, s.rebind(`
		SELECT id, parent_id, name, icon, color, is_system
		FROM categories WHERE workspace_id = ? ORDER BY name, id
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Category
	for rows.Next() {
		c := domain.Category{WorkspaceID: workspaceID}
		var parent sql.NullString
		if err := rows.Scan(&c.ID, &parent, &c.Name, &c.Icon, &c.Color, &c.IsSystem); err != nil {
			return nil, err
		}
		c.ParentID = stringPtr(parent)
		out = append(out, c)
	}
	return out, rows.Err()
}

// countMoveSideEffects counts the shares that end and the links that split.
func (s *Store) countMoveSideEffects(ctx context.Context, tx *sql.Tx, src string, accountIDs []string, res *domain.MoveResult) error {
	recipients := map[string]bool{}
	links := map[string]bool{}
	for _, id := range accountIDs {
		users, err := queryStrings(ctx, tx, s.rebind(`SELECT user_id FROM account_shares WHERE account_id = ?`), id)
		if err != nil {
			return err
		}
		for _, u := range users {
			recipients[u] = true
		}
		// A link is one row: the linked account pointing at its primary.
		linked, err := queryStrings(ctx, tx, s.rebind(`
			SELECT id FROM accounts
			WHERE workspace_id = ? AND linked_account_id IS NOT NULL AND (id = ? OR linked_account_id = ?)
		`), src, id, id)
		if err != nil {
			return err
		}
		for _, l := range linked {
			links[l] = true
		}
		var hasPerson bool
		if err := tx.QueryRowContext(ctx, s.rebind(`SELECT person_id IS NOT NULL FROM accounts WHERE id = ?`), id).Scan(&hasPerson); err != nil {
			return err
		}
		if hasPerson {
			res.AccountPersonsCleared++
		}
	}
	res.SharesEnded, res.LinksSplit = len(recipients), len(links)
	return nil
}

func (s *Store) applyMove(
	ctx context.Context, tx *sql.Tx,
	src, dst string, accountIDs []string, conn *moveConn,
	txs []moveTx, cats *categoryPlan, reopened []string, reencrypt ReencryptFunc,
) error {
	now := formatTime(time.Now().UTC())
	exec := func(query string, args ...any) error {
		_, err := tx.ExecContext(ctx, s.rebind(query), args...)
		return err
	}

	// Links and duplicate marks never span workspaces: split them before the move.
	if err := s.detachLinks(ctx, tx, src, accountIDs); err != nil {
		return err
	}
	for _, id := range reopened {
		if err := exec(`UPDATE transactions SET is_internal_transfer = FALSE, updated_at = ? WHERE id = ?`, now, id); err != nil {
			return err
		}
	}
	for _, c := range cats.created {
		if err := exec(`
			INSERT INTO categories (id, workspace_id, parent_id, name, icon, color, is_system, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, c.ID, dst, nullStringPtr(c.ParentID), c.Name, c.Icon, c.Color, c.IsSystem, formatTime(c.CreatedAt)); err != nil {
			return err
		}
	}

	if conn != nil {
		cfg := conn.encryptedConfig
		if cfg != "" {
			if reencrypt == nil {
				return errors.New("vault re-encryption callback required to move encrypted connection")
			}
			var err error
			cfg, err = reencrypt(cfg,
				fmt.Sprintf("workspace:%s:connection:%s", src, conn.id),
				fmt.Sprintf("workspace:%s:connection:%s", dst, conn.id))
			if err != nil {
				return fmt.Errorf("re-encrypt connection config: %w", err)
			}
		}
		if err := exec(`
			UPDATE connections SET workspace_id = ?, encrypted_config = ?, updated_at = ? WHERE id = ?
		`, dst, cfg, now, conn.id); err != nil {
			return err
		}
		if err := exec(`UPDATE oauth_states SET workspace_id = ? WHERE connection_id = ?`, dst, conn.id); err != nil {
			return err
		}
	}

	for _, id := range accountIDs {
		if err := exec(`
			UPDATE accounts SET workspace_id = ?, person_id = NULL, updated_at = ? WHERE workspace_id = ? AND id = ?
		`, dst, now, src, id); err != nil {
			return err
		}
		if err := s.endAccountShares(ctx, tx, id); err != nil {
			return err
		}
		if err := exec(`
			UPDATE transactions SET workspace_id = ?, contract_id = NULL, person_id = NULL, updated_at = ?
			WHERE workspace_id = ? AND account_id = ?
		`, dst, now, src, id); err != nil {
			return err
		}
		for from, to := range cats.target {
			if err := exec(`
				UPDATE transactions SET category_id = ? WHERE account_id = ? AND category_id = ?
			`, to, id, from); err != nil {
				return err
			}
		}
		// Whatever has no counterpart (a category deleted meanwhile) must not point back.
		if err := exec(`
			UPDATE transactions SET category_id = NULL
			WHERE account_id = ? AND category_id IS NOT NULL
			  AND category_id NOT IN (SELECT id FROM categories WHERE workspace_id = ?)
		`, id, dst); err != nil {
			return err
		}
	}

	for _, t := range txs {
		if !t.moving || t.raw == "" || reencrypt == nil {
			continue
		}
		enc, err := reencrypt(t.raw,
			fmt.Sprintf("workspace:%s:account:%s", src, t.accountID),
			fmt.Sprintf("workspace:%s:account:%s", dst, t.accountID))
		if err != nil {
			return fmt.Errorf("re-encrypt transaction payload: %w", err)
		}
		if err := exec(`UPDATE transactions SET raw_payload_encrypted = ? WHERE id = ?`, enc, t.id); err != nil {
			return err
		}
	}
	return nil
}
