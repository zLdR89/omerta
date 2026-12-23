package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/banks"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/domain"
)

// BackfillAccountLabels repairs accounts imported before raw identifiers in account labels
// were recognised: a label that is a valid IBAN becomes the account's IBAN (hash and mask,
// so merge suggestions can match the bank account) and its masked form the name; a full
// card number in a label is reduced to its last four digits. hashIBAN is the vault's keyed
// IBAN hash. It returns the number of updated accounts and is safe to run on every start.
func (s *Store) BackfillAccountLabels(ctx context.Context, hashIBAN func(string) string) (int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name FROM accounts WHERE iban_hash = ''`)
	if err != nil {
		return 0, err
	}
	type fix struct{ id, name, iban string }
	var fixes []fix
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			_ = rows.Close()
			return 0, err
		}
		if newName, iban := crypto.AccountLabelIdentity(name); newName != name || iban != "" {
			fixes = append(fixes, fix{id: id, name: newName, iban: iban})
		}
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	now := formatTime(time.Now().UTC())
	for _, f := range fixes {
		masked, hash := "", ""
		if f.iban != "" {
			masked, hash = crypto.MaskIBAN(f.iban), hashIBAN(f.iban)
		}
		if _, err := s.db.ExecContext(ctx, s.rebind(`
			UPDATE accounts
			SET name = ?, iban_masked = CASE WHEN ? = '' THEN iban_masked ELSE ? END,
			    iban_hash = ?, updated_at = ?
			WHERE id = ?
		`), f.name, masked, masked, hash, now, f.id); err != nil {
			return 0, err
		}
	}
	return len(fixes), nil
}

// BackfillAccountIdentities computes identity_hash for existing non-IBAN accounts whose
// display name contains an e-mail address (PayPal) or a masked payment card number
// (e.g. "Card **** 0118", "434499xxxxxx2018"). Safe to run on every start.
func (s *Store) BackfillAccountIdentities(ctx context.Context, hashIdentity func(kind, value string) string) (int, error) {
	if hashIdentity == nil {
		return 0, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, name FROM accounts WHERE identity_hash = '' AND iban_hash = ''`)
	if err != nil {
		return 0, err
	}
	type fix struct{ id, hash string }
	var fixes []fix
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			_ = rows.Close()
			return 0, err
		}
		if email := crypto.ExtractEmail(name); email != "" {
			if h := hashIdentity("email", email); h != "" {
				fixes = append(fixes, fix{id: id, hash: h})
			}
			continue
		}
		if last4 := crypto.ExtractMaskedCardLast4(name); last4 != "" {
			if h := hashIdentity("card_last4", last4); h != "" {
				fixes = append(fixes, fix{id: id, hash: h})
			}
		}
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	now := formatTime(time.Now().UTC())
	for _, f := range fixes {
		if _, err := s.db.ExecContext(ctx, s.rebind(`
			UPDATE accounts
			SET identity_hash = ?, updated_at = ?
			WHERE id = ?
		`), f.hash, now, f.id); err != nil {
			return 0, err
		}
	}
	return len(fixes), nil
}

// BackfillBankNames fills bank_name for accounts synced before it existed: live
// connections are named after their bank, and e-mail labels of imports identify PayPal.
// Full IBANs are not stored, so imported IBAN accounts get their bank on the next import.
func (s *Store) BackfillBankNames(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE accounts
		SET bank_name = (SELECT c.name FROM connections c WHERE c.id = accounts.connection_id)
		WHERE bank_name = ''
		  AND connection_id IN (SELECT id FROM connections
		                        WHERE provider NOT IN ('manual_import', 'finanzguru_xlsx', 'csv_import'))
	`)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	// An imported account with the same IBAN as a live account belongs to the same bank.
	res, err = s.db.ExecContext(ctx, `
		UPDATE accounts
		SET bank_name = (SELECT o.bank_name FROM accounts o
		                 WHERE o.workspace_id = accounts.workspace_id AND o.iban_hash = accounts.iban_hash
		                   AND o.id <> accounts.id AND o.bank_name <> ''
		                 ORDER BY o.created_at LIMIT 1)
		WHERE bank_name = '' AND iban_hash <> ''
		  AND EXISTS (SELECT 1 FROM accounts o
		              WHERE o.workspace_id = accounts.workspace_id AND o.iban_hash = accounts.iban_hash
		                AND o.id <> accounts.id AND o.bank_name <> '')
	`)
	if err != nil {
		return n, err
	}
	m, _ := res.RowsAffected()
	n += m
	rows, err := s.db.QueryContext(ctx, `SELECT id, name FROM accounts WHERE bank_name = ''`)
	if err != nil {
		return n, err
	}
	type bankFix struct{ id, bank string }
	var bankFixes []bankFix
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			_ = rows.Close()
			return n, err
		}
		if b := banks.NameForLabel(name); b != "" {
			bankFixes = append(bankFixes, bankFix{id: id, bank: b})
		}
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return n, err
	}
	for _, f := range bankFixes {
		if _, err := s.db.ExecContext(ctx, s.rebind(`UPDATE accounts SET bank_name = ? WHERE id = ?`), f.bank, f.id); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// BackfillAccountTypes re-derives the type of accounts synced before it was refined with
// bank, product and label. Types set by the user stay. Safe to run on every start.
func (s *Store) BackfillAccountTypes(ctx context.Context) (int, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, a.account_type, a.bank_name, a.product, a.name, a.iban_hash,
		       EXISTS (SELECT 1 FROM accounts o
		               WHERE o.connection_id = a.connection_id AND o.iban_hash = a.iban_hash
		                 AND a.iban_hash <> '' AND o.currency <> a.currency)
		FROM accounts a WHERE a.account_type_locked = FALSE`)
	if err != nil {
		return 0, err
	}
	type fix struct{ id, typ string }
	var fixes []fix
	for rows.Next() {
		var id, ibanHash string
		var f banks.AccountFacts
		if err := rows.Scan(&id, &f.ReportedType, &f.BankName, &f.Product, &f.Name, &ibanHash, &f.CurrencyPocket); err != nil {
			_ = rows.Close()
			return 0, err
		}
		f.HasIBAN = ibanHash != ""
		if typ := banks.ClassifyAccount(f); typ != f.ReportedType {
			fixes = append(fixes, fix{id, typ})
		}
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	now := formatTime(time.Now().UTC())
	for _, f := range fixes {
		if _, err := s.db.ExecContext(ctx, s.rebind(`UPDATE accounts SET account_type = ?, updated_at = ? WHERE id = ?`), f.typ, now, f.id); err != nil {
			return 0, err
		}
	}
	return len(fixes), nil
}

// fillLastTransactionDates sets LastTransactionAt on each account from its newest booking,
// so clients can tell active accounts from dormant ones (closed cards, empty currency pockets).
func (s *Store) fillLastTransactionDates(ctx context.Context, accts []domain.Account) error {
	if len(accts) == 0 {
		return nil
	}
	workspaces := map[string]bool{}
	for _, a := range accts {
		workspaces[a.WorkspaceID] = true
	}
	last := make(map[string]time.Time, len(accts))
	for wsID := range workspaces {
		rows, err := s.db.QueryContext(ctx, s.rebind(`
			SELECT COALESCE(a.linked_account_id, t.account_id), MAX(t.booking_date)
			FROM transactions t JOIN accounts a ON a.id = t.account_id
			WHERE t.workspace_id = ? GROUP BY COALESCE(a.linked_account_id, t.account_id)
		`), wsID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			var raw sql.NullString
			if err := rows.Scan(&id, &raw); err != nil {
				_ = rows.Close()
				return err
			}
			if raw.Valid {
				if t, err := parseTime(raw.String); err == nil {
					last[id] = t
				}
			}
		}
		_ = rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	for i := range accts {
		if t, ok := last[accts[i].ID]; ok {
			t := t
			accts[i].LastTransactionAt = &t
		}
	}
	return nil
}

// ProtectImportAccountKeys replaces import account keys that still hold the raw label
// (older imports keyed accounts by the full IBAN, card number or e-mail address) with
// importKey's keyed hash, so the raw identifier leaves the database. Before the label is
// dropped it names the bank (the BLZ of an IBAN, an e-mail label for PayPal) where none is
// set yet. A key that would collide with another account of the connection is left alone.
func (s *Store) ProtectImportAccountKeys(ctx context.Context, importKey func(string) string, keyPrefix string) (int, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, a.connection_id, a.external_id, a.bank_name
		FROM accounts a JOIN connections c ON c.id = a.connection_id
		WHERE c.provider IN ('manual_import', 'finanzguru_xlsx', 'csv_import')`)
	if err != nil {
		return 0, err
	}
	type acct struct{ id, conn, ext, bank string }
	var all []acct
	for rows.Next() {
		var a acct
		if err := rows.Scan(&a.id, &a.conn, &a.ext, &a.bank); err != nil {
			_ = rows.Close()
			return 0, err
		}
		all = append(all, a)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	taken := make(map[string]bool, len(all))
	for _, a := range all {
		taken[a.conn+"|"+a.ext] = true
	}
	now := formatTime(time.Now().UTC())
	n := 0
	for _, a := range all {
		if strings.HasPrefix(a.ext, keyPrefix) {
			continue
		}
		bank := a.bank
		if bank == "" {
			label := a.ext
			if i := strings.Index(label, ":"); i >= 0 && i < 8 {
				label = label[i+1:]
			}
			if bank = banks.NameForIBAN(label); bank == "" {
				bank = banks.NameForLabel(label)
			}
		}
		key := importKey(a.ext)
		if taken[a.conn+"|"+key] {
			continue
		}
		if _, err := s.db.ExecContext(ctx, s.rebind(`
			UPDATE accounts SET external_id = ?, bank_name = ?, updated_at = ? WHERE id = ?
		`), key, bank, now, a.id); err != nil {
			return n, err
		}
		taken[a.conn+"|"+key] = true
		n++
	}
	return n, nil
}
