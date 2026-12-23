package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

// Linked accounts: one real account seen through several sources (a live connection, one or
// more imports, an older connection) is shown as one account. Rows are never moved: each
// source keeps its own bookings, so removing a connection cannot take the history of
// another source with it. Bookings that two sources both hold are marked as duplicates of
// the more trusted copy and hidden (see duplicates.go).

// importProviders are connection providers that only ever import files.
var importProviders = map[string]bool{"manual_import": true, "finanzguru_xlsx": true, "csv_import": true}

// RefreshLinks links accounts that share an IBAN and currency and recomputes the duplicate
// marks of every given workspace.
func (s *Store) RefreshLinks(ctx context.Context, workspaceIDs ...string) error {
	for _, ws := range workspaceIDs {
		if err := s.AutoLinkAccounts(ctx, ws); err != nil {
			return fmt.Errorf("link accounts: %w", err)
		}
		if _, err := s.ReconcileDuplicates(ctx, ws); err != nil {
			return fmt.Errorf("reconcile duplicates: %w", err)
		}
	}
	return nil
}

// RefreshAllLinks runs RefreshLinks for every workspace (at start-up, so existing data is
// linked and deduplicated without a new import).
func (s *Store) RefreshAllLinks(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM workspaces`)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	return s.RefreshLinks(ctx, ids...)
}

func (s *Store) providersByConnection(ctx context.Context, workspaceID string) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT DISTINCT c.id, c.provider FROM connections c
		JOIN accounts a ON a.connection_id = c.id
		WHERE a.workspace_id = ?
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]string{}
	for rows.Next() {
		var id, p string
		if err := rows.Scan(&id, &p); err != nil {
			return nil, err
		}
		out[id] = p
	}
	return out, rows.Err()
}

// AutoLinkAccounts links accounts of one workspace that share IBAN and currency: the live
// account (the most recently refreshed one if there are several) becomes the primary,
// otherwise the oldest account. Accounts whose link the user split are left alone.
func (s *Store) AutoLinkAccounts(ctx context.Context, workspaceID string) error {
	accts, err := s.ListAccountsWithLinked(ctx, workspaceID)
	if err != nil {
		return err
	}
	providers, err := s.providersByConnection(ctx, workspaceID)
	if err != nil {
		return err
	}
	want := map[string]*string{} // account id -> desired linked_account_id
	byID := map[string]domain.Account{}
	for _, a := range accts {
		byID[a.ID] = a
		want[a.ID] = a.LinkedAccountID
	}
	groups := map[string][]domain.Account{}
	for _, a := range accts {
		if a.LinkLocked {
			continue
		}
		if h := strings.TrimSpace(a.IBANHash); h != "" {
			k := "iban|" + h + "|" + strings.ToUpper(a.Currency)
			groups[k] = append(groups[k], a)
		} else if ih := strings.TrimSpace(a.IdentityHash); ih != "" {
			k := "id|" + ih + "|" + strings.ToUpper(a.Currency)
			groups[k] = append(groups[k], a)
		}
	}
	sameAccount := map[string]string{} // account id -> primary with the same IBAN or identity
	for _, g := range groups {
		if len(g) < 2 {
			continue
		}
		sort.SliceStable(g, func(i, j int) bool {
			li, lj := !importProviders[providers[g[i].ConnectionID]], !importProviders[providers[g[j].ConnectionID]]
			if li != lj {
				return li
			}
			if li {
				ti, tj := timeOrZero(g[i].BalanceUpdatedAt), timeOrZero(g[j].BalanceUpdatedAt)
				if !ti.Equal(tj) {
					return ti.After(tj)
				}
			}
			if !g[i].CreatedAt.Equal(g[j].CreatedAt) {
				return g[i].CreatedAt.Before(g[j].CreatedAt)
			}
			return g[i].ID < g[j].ID
		})
		primary := g[0].ID
		want[primary] = nil
		for _, a := range g[1:] {
			p := primary
			want[a.ID] = &p
			sameAccount[a.ID] = primary
		}
	}
	// Flatten chains (a manual link to an account that is itself linked now).
	for id, target := range want {
		seen := map[string]bool{id: true}
		for target != nil {
			next, ok := want[*target]
			if !ok || next == nil || seen[*target] {
				break
			}
			seen[*target] = true
			target = next
		}
		if target != nil && *target == id {
			target = nil
		}
		want[id] = target
	}
	now := formatTime(time.Now().UTC())
	for id, target := range want {
		cur := byID[id].LinkedAccountID
		if ptrEq(cur, target) {
			continue
		}
		if _, err := s.db.ExecContext(ctx, s.rebind(`
			UPDATE accounts SET linked_account_id = ?, updated_at = ? WHERE workspace_id = ? AND id = ?
		`), nullStringPtr(target), now, workspaceID, id); err != nil {
			return err
		}
		if target != nil && sameAccount[id] == *target {
			if err := s.moveAccountShares(ctx, id, *target); err != nil {
				return err
			}
		}
	}
	return nil
}

// LinkAccount links source into target (manual "merge"): the source's history shows under
// target, bookings both hold are hidden once. Reversible with UnlinkAccount.
func (s *Store) LinkAccount(ctx context.Context, workspaceID, sourceID, targetID string) error {
	if sourceID == "" || targetID == "" {
		return errors.New("source_account_id and target_account_id are required")
	}
	if sourceID == targetID {
		return errors.New("source and target accounts must be different")
	}
	src, err := s.GetAccount(ctx, workspaceID, sourceID)
	if err != nil {
		return fmt.Errorf("source account: %w", err)
	}
	dst, err := s.GetAccount(ctx, workspaceID, targetID)
	if err != nil {
		return fmt.Errorf("target account: %w", err)
	}
	if src.Currency != "" && dst.Currency != "" && !strings.EqualFold(src.Currency, dst.Currency) {
		return fmt.Errorf("cannot merge accounts with different currencies (%s vs %s)", src.Currency, dst.Currency)
	}
	primary := targetID
	if dst.LinkedAccountID != nil {
		primary = *dst.LinkedAccountID
	}
	if primary == sourceID {
		return errors.New("target account is already linked into the source")
	}
	now := formatTime(time.Now().UTC())
	// The two may be different accounts, so shares and open invites of both end here instead
	// of silently growing to the other one's bookings.
	for _, id := range []string{sourceID, primary} {
		if err := s.endAccountShares(ctx, s.db, id); err != nil {
			return err
		}
	}
	// Accounts linked into the source follow it to the new primary.
	if _, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE accounts SET linked_account_id = ?, updated_at = ?
		WHERE workspace_id = ? AND (id = ? OR linked_account_id = ?)
	`), primary, now, workspaceID, sourceID, sourceID); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE accounts SET link_locked = FALSE, updated_at = ? WHERE workspace_id = ? AND id = ?
	`), now, workspaceID, sourceID); err != nil {
		return err
	}
	if src.PersonID != nil && dst.PersonID == nil {
		if _, err := s.db.ExecContext(ctx, s.rebind(`
			UPDATE accounts SET person_id = ?, updated_at = ? WHERE workspace_id = ? AND id = ?
		`), *src.PersonID, now, workspaceID, primary); err != nil {
			return err
		}
	}
	_, err = s.ReconcileDuplicates(ctx, workspaceID)
	return err
}

// UnlinkAccount splits a linked source off its primary again (or, called on a primary, all
// its sources). Split sources are not linked automatically again; their duplicate marks go.
func (s *Store) UnlinkAccount(ctx context.Context, workspaceID, accountID string) error {
	acct, err := s.GetAccount(ctx, workspaceID, accountID)
	if err != nil {
		return err
	}
	var ids []string
	if acct.LinkedAccountID != nil {
		ids = []string{accountID}
	} else {
		all, err := s.ListAccountsWithLinked(ctx, workspaceID)
		if err != nil {
			return err
		}
		for _, a := range all {
			if a.LinkedAccountID != nil && *a.LinkedAccountID == accountID {
				ids = append(ids, a.ID)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	if err := s.detachLinks(ctx, s.db, workspaceID, ids); err != nil {
		return err
	}
	now := formatTime(time.Now().UTC())
	for _, id := range ids {
		if _, err := s.db.ExecContext(ctx, s.rebind(`
			UPDATE accounts SET linked_account_id = NULL, link_locked = TRUE, updated_at = ?
			WHERE workspace_id = ? AND id = ?
		`), now, workspaceID, id); err != nil {
			return err
		}
	}
	_, err = s.ReconcileDuplicates(ctx, workspaceID)
	return err
}

// detachLinks removes every link and duplicate mark touching the given accounts (before
// they move to another workspace). Links are not locked: they may form again.
func (s *Store) detachLinks(ctx context.Context, ex execer, workspaceID string, accountIDs []string) error {
	for _, id := range accountIDs {
		if _, err := ex.ExecContext(ctx, s.rebind(`
			UPDATE accounts SET linked_account_id = NULL
			WHERE workspace_id = ? AND (id = ? OR linked_account_id = ?)
		`), workspaceID, id, id); err != nil {
			return err
		}
		if _, err := ex.ExecContext(ctx, s.rebind(`
			UPDATE transactions SET duplicate_of = NULL, duplicate_state = ''
			WHERE workspace_id = ? AND duplicate_state <> 'kept' AND (account_id = ?
			   OR duplicate_of IN (SELECT id FROM transactions WHERE account_id = ?))
		`), workspaceID, id, id); err != nil {
			return err
		}
	}
	return nil
}

// ReconcileResult counts the duplicate marks after a reconcile run.
type ReconcileResult struct {
	Hidden   int
	Suspects int
}

type dupDBRow struct {
	dupRow
	Account   string
	CreatedAt string
	Category  sql.NullString
	Contract  sql.NullString
	Person    sql.NullString
	Note      string
}

// ReconcileDuplicates recomputes the automatic duplicate marks of one workspace. Each
// primary account and its linked sources form one group; groups whose rows all come from
// one batch are skipped (nothing to compare). Classification of a hidden copy moves to the
// visible booking when that one has none.
func (s *Store) ReconcileDuplicates(ctx context.Context, workspaceID string) (ReconcileResult, error) {
	var res ReconcileResult
	accts, err := s.ListAccountsWithLinked(ctx, workspaceID)
	if err != nil {
		return res, err
	}
	providers, err := s.providersByConnection(ctx, workspaceID)
	if err != nil {
		return res, err
	}
	groupOf := map[string]string{}
	for _, a := range accts {
		g := a.ID
		if a.LinkedAccountID != nil {
			g = *a.LinkedAccountID
		}
		groupOf[a.ID] = g
	}
	live := map[string]bool{}
	for _, a := range accts {
		live[a.ID] = !importProviders[providers[a.ConnectionID]]
	}

	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, account_id, batch_id, booking_date, amount_minor, currency,
		       counterparty_name, remittance_info, COALESCE(duplicate_of, ''), duplicate_state,
		       created_at, category_id, contract_id, person_id, note
		FROM transactions WHERE workspace_id = ?
	`), workspaceID)
	if err != nil {
		return res, err
	}
	byGroup := map[string][]dupDBRow{}
	for rows.Next() {
		var r dupDBRow
		var booking string
		if err := rows.Scan(&r.ID, &r.Account, &r.Batch, &booking, &r.Amount, &r.Cur,
			&r.CP, &r.Rem, &r.DupOf, &r.State, &r.CreatedAt, &r.Category, &r.Contract, &r.Person, &r.Note); err != nil {
			_ = rows.Close()
			return res, err
		}
		bd, err := parseTime(booking)
		if err != nil {
			_ = rows.Close()
			return res, err
		}
		r.Day = int(bd.UTC().Unix() / 86400)
		if r.Batch == "" {
			r.Batch = "account:" + r.Account
		}
		g, ok := groupOf[r.Account]
		if !ok {
			g = r.Account
		}
		byGroup[g] = append(byGroup[g], r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return res, err
	}
	_ = rows.Close()

	now := formatTime(time.Now().UTC())
	for _, grp := range byGroup {
		batchSet := map[string]bool{}
		marked := false
		for _, r := range grp {
			batchSet[r.Batch] = true
			if r.DupOf != "" || r.State != "" {
				marked = true
			}
		}
		if len(batchSet) < 2 && !marked {
			continue
		}
		// Authority: live sources first, then by the age of their oldest row.
		type bInfo struct {
			live  bool
			first string
		}
		info := map[string]*bInfo{}
		for _, r := range grp {
			bi := info[r.Batch]
			if bi == nil {
				bi = &bInfo{live: live[r.Account], first: r.CreatedAt}
				info[r.Batch] = bi
			}
			if r.CreatedAt < bi.first {
				bi.first = r.CreatedAt
			}
		}
		order := make([]string, 0, len(info))
		for b := range info {
			order = append(order, b)
		}
		sort.Slice(order, func(i, j int) bool {
			a, b := info[order[i]], info[order[j]]
			if a.live != b.live {
				return a.live
			}
			if a.first != b.first {
				return a.first < b.first
			}
			return order[i] < order[j]
		})
		plain := make([]dupRow, len(grp))
		idx := map[string]int{}
		for i, r := range grp {
			plain[i] = r.dupRow
			idx[r.ID] = i
		}
		decisions := matchDuplicates(plain, order)
		for i, r := range grp {
			d := decisions[r.ID]
			switch {
			case d.DupOf != "" && d.State != domain.DuplicateSuspect:
				res.Hidden++
			case d.State == domain.DuplicateSuspect:
				res.Suspects++
			}
			if d.DupOf == r.DupOf && d.State == r.State {
				continue
			}
			if _, err := s.db.ExecContext(ctx, s.rebind(`
				UPDATE transactions SET duplicate_of = ?, duplicate_state = ?, updated_at = ?
				WHERE workspace_id = ? AND id = ?
			`), nullIfEmpty(d.DupOf), d.State, now, workspaceID, r.ID); err != nil {
				return res, err
			}
			grp[i].DupOf, grp[i].State = d.DupOf, d.State
			// A newly hidden copy hands its classification to the visible booking.
			if d.DupOf != "" && d.State != domain.DuplicateSuspect {
				if t, ok := idx[d.DupOf]; ok {
					if err := s.inheritClassification(ctx, workspaceID, grp[t], r, now); err != nil {
						return res, err
					}
				}
			}
		}
	}
	return res, nil
}

func (s *Store) inheritClassification(ctx context.Context, workspaceID string, target, src dupDBRow, now string) error {
	if (target.Category.Valid || !src.Category.Valid) && (target.Contract.Valid || !src.Contract.Valid) &&
		(target.Person.Valid || !src.Person.Valid) && (target.Note != "" || src.Note == "") {
		return nil
	}
	_, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE transactions
		SET category_id = COALESCE(category_id, ?), contract_id = COALESCE(contract_id, ?),
		    person_id = COALESCE(person_id, ?), note = CASE WHEN note = '' THEN ? ELSE note END, updated_at = ?
		WHERE workspace_id = ? AND id = ?
	`), nullStr(src.Category), nullStr(src.Contract), nullStr(src.Person), src.Note, now, workspaceID, target.ID)
	return err
}

// SetTransactionDuplicate records the user's decision on a booking: "confirm" hides an
// open suspect, "keep" marks it (or a hidden copy) as no duplicate for good.
func (s *Store) SetTransactionDuplicate(ctx context.Context, workspaceID, txID, action string) (*domain.Transaction, error) {
	t, err := s.GetTransaction(ctx, workspaceID, txID)
	if err != nil {
		return nil, err
	}
	now := formatTime(time.Now().UTC())
	switch action {
	case "confirm":
		if t.DuplicateOf == nil {
			return nil, errors.New("booking has no duplicate candidate")
		}
		_, err = s.db.ExecContext(ctx, s.rebind(`
			UPDATE transactions SET duplicate_state = 'confirmed', updated_at = ? WHERE workspace_id = ? AND id = ?
		`), now, workspaceID, txID)
	case "keep":
		_, err = s.db.ExecContext(ctx, s.rebind(`
			UPDATE transactions SET duplicate_of = NULL, duplicate_state = 'kept', updated_at = ? WHERE workspace_id = ? AND id = ?
		`), now, workspaceID, txID)
	default:
		return nil, fmt.Errorf("unknown action %q (want confirm or keep)", action)
	}
	if err != nil {
		return nil, err
	}
	if _, err := s.ReconcileDuplicates(ctx, workspaceID); err != nil {
		return nil, err
	}
	return s.GetTransaction(ctx, workspaceID, txID)
}

// PreviewLink counts what linking source into target would do: bookings that stay visible
// and bookings hidden as duplicates.
func (s *Store) PreviewLink(ctx context.Context, workspaceID, sourceID, targetID string) (visible, hidden int, err error) {
	load := func(accountID string, batchPrefix string) ([]dupRow, error) {
		txs, err := s.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: workspaceID, AccountID: accountID, Unlimited: true})
		if err != nil {
			return nil, err
		}
		out := make([]dupRow, 0, len(txs))
		for _, t := range txs {
			b := t.BatchID
			if b == "" {
				b = "account:" + t.SourceAccountID
			}
			out = append(out, dupRow{ID: t.ID, Batch: batchPrefix + b, Day: int(t.BookingDate.UTC().Unix() / 86400),
				Amount: t.AmountMinor, Cur: t.Currency, CP: t.CounterpartyName, Rem: t.RemittanceInfo})
		}
		return out, nil
	}
	dst, err := load(targetID, "t:")
	if err != nil {
		return 0, 0, err
	}
	src, err := load(sourceID, "s:")
	if err != nil {
		return 0, 0, err
	}
	var order []string
	seen := map[string]bool{}
	for _, r := range append(append([]dupRow{}, dst...), src...) {
		if !seen[r.Batch] {
			seen[r.Batch] = true
			order = append(order, r.Batch)
		}
	}
	dec := matchDuplicates(append(dst, src...), order)
	for _, r := range src {
		if d := dec[r.ID]; d.DupOf != "" && d.State != domain.DuplicateSuspect {
			hidden++
		} else {
			visible++
		}
	}
	return visible, hidden, nil
}

// MergeAccounts links source into target (kept under its old name for the API): nothing is
// moved or deleted, the result counts the source's visible and hidden bookings.
func (s *Store) MergeAccounts(ctx context.Context, workspaceID, sourceAccountID, targetAccountID string, dryRun bool) (*domain.AccountMergeResult, error) {
	if sourceAccountID == "" || targetAccountID == "" {
		return nil, errors.New("source_account_id and target_account_id are required")
	}
	if sourceAccountID == targetAccountID {
		return nil, errors.New("source and target accounts must be different")
	}
	if _, err := s.GetAccount(ctx, workspaceID, sourceAccountID); err != nil {
		return nil, fmt.Errorf("source account: %w", err)
	}
	if _, err := s.GetAccount(ctx, workspaceID, targetAccountID); err != nil {
		return nil, fmt.Errorf("target account: %w", err)
	}
	visible, hidden, err := s.PreviewLink(ctx, workspaceID, sourceAccountID, targetAccountID)
	if err != nil {
		return nil, err
	}
	res := &domain.AccountMergeResult{
		SourceAccountID:          sourceAccountID,
		TargetAccountID:          targetAccountID,
		TransactionsMoved:        visible,
		TransactionsDeduplicated: hidden,
		DryRun:                   dryRun,
	}
	if dryRun {
		return res, nil
	}
	if err := s.LinkAccount(ctx, workspaceID, sourceAccountID, targetAccountID); err != nil {
		return nil, err
	}
	return res, nil
}

// fillAccountLinks adds the linked sources of each primary and groups currency pockets
// (same IBAN on the same connection, other currency) under their main pocket.
func (s *Store) fillAccountLinks(ctx context.Context, workspaceID string, accts []domain.Account) error {
	if len(accts) == 0 {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT a.id, a.linked_account_id, a.name, a.nickname, COALESCE(c.provider, ''),
		       (SELECT COUNT(*) FROM transactions t WHERE t.account_id = a.id),
		       (SELECT COUNT(*) FROM transactions t WHERE t.account_id = a.id
		          AND t.duplicate_of IS NOT NULL AND t.duplicate_state <> 'suspect')
		FROM accounts a LEFT JOIN connections c ON c.id = a.connection_id
		WHERE a.workspace_id = ? AND a.linked_account_id IS NOT NULL
		ORDER BY a.created_at ASC
	`), workspaceID)
	if err != nil {
		return err
	}
	sources := map[string][]domain.LinkedSource{}
	for rows.Next() {
		var ls domain.LinkedSource
		var primary, nickname string
		if err := rows.Scan(&ls.AccountID, &primary, &ls.Name, &nickname, &ls.Provider, &ls.TransactionCount, &ls.HiddenDuplicates); err != nil {
			_ = rows.Close()
			return err
		}
		if strings.TrimSpace(nickname) != "" {
			ls.Name = nickname
		}
		sources[primary] = append(sources[primary], ls)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	pockets := map[string][]int{}
	for i := range accts {
		accts[i].LinkedSources = sources[accts[i].ID]
		if h := strings.TrimSpace(accts[i].IBANHash); h != "" {
			k := accts[i].ConnectionID + "|iban:" + h
			pockets[k] = append(pockets[k], i)
		} else if ih := strings.TrimSpace(accts[i].IdentityHash); ih != "" {
			k := accts[i].ConnectionID + "|id:" + ih
			pockets[k] = append(pockets[k], i)
		}
	}
	counts, err := s.transactionCounts(ctx, workspaceID)
	if err != nil {
		return err
	}
	for _, idx := range pockets {
		if len(idx) < 2 {
			continue
		}
		main := idx[0]
		for _, i := range idx[1:] {
			if counts[accts[i].ID] > counts[accts[main].ID] ||
				(counts[accts[i].ID] == counts[accts[main].ID] && accts[i].CreatedAt.Before(accts[main].CreatedAt)) {
				main = i
			}
		}
		for _, i := range idx {
			if i != main && !strings.EqualFold(accts[i].Currency, accts[main].Currency) {
				p := accts[main].ID
				accts[i].CurrencyParentID = &p
			}
		}
	}
	return nil
}

// transactionCounts counts the visible bookings of each account, linked sources included
// under their primary.
func (s *Store) transactionCounts(ctx context.Context, workspaceID string) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT COALESCE(a.linked_account_id, t.account_id), COUNT(*)
		FROM transactions t JOIN accounts a ON a.id = t.account_id
		WHERE t.workspace_id = ? AND (t.duplicate_of IS NULL OR t.duplicate_state = 'suspect')
		GROUP BY COALESCE(a.linked_account_id, t.account_id)
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

func timeOrZero(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func ptrEq(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullStr(v sql.NullString) any {
	if !v.Valid {
		return nil
	}
	return v.String
}
