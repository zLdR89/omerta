package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zLdR89/omerta/internal/domain"
)

// TransactionPatch holds optional fields to update on a transaction.
// Setting a nullable *string field to "" clears it to NULL; nil leaves it unchanged.
type TransactionPatch struct {
	CategoryID         *string
	ContractID         *string
	PersonID           *string
	CounterpartyName   *string
	IsInternalTransfer *bool
}

// ReencryptFunc re-encrypts ciphertext bound to oldAAD under newAAD.
type ReencryptFunc func(ciphertext, oldAAD, newAAD string) (string, error)

// ---------------- Workspaces (Phase 2) ----------------

func (s *Store) UpdateWorkspace(ctx context.Context, ws *domain.Workspace) error {
	if ws.Kind == "" {
		ws.Kind = "personal"
	}
	if ws.DefaultCurrency == "" {
		ws.DefaultCurrency = "EUR"
	}
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE workspaces
		SET name = ?, kind = ?, default_currency = ?
		WHERE id = ?
	`), ws.Name, ws.Kind, ws.DefaultCurrency, ws.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteWorkspace(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM workspaces WHERE id = ?`), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------- Persons (Phase 2) ----------------

func (s *Store) CreatePerson(ctx context.Context, p *domain.Person) error {
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now().UTC()
	}
	p.Name = strings.TrimSpace(p.Name)
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO persons (id, workspace_id, name, color, is_shared, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`), p.ID, p.WorkspaceID, p.Name, p.Color, p.IsShared, formatTime(p.CreatedAt))
	return err
}

func (s *Store) GetPerson(ctx context.Context, workspaceID, id string) (*domain.Person, error) {
	var p domain.Person
	var createdAt string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, workspace_id, name, color, is_shared, created_at
		FROM persons
		WHERE workspace_id = ? AND id = ?
	`), workspaceID, id).Scan(&p.ID, &p.WorkspaceID, &p.Name, &p.Color, &p.IsShared, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.CreatedAt, err = parseTime(createdAt)
	return &p, err
}

func (s *Store) ListPersons(ctx context.Context, workspaceID string) ([]domain.Person, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, workspace_id, name, color, is_shared, created_at
		FROM persons
		WHERE workspace_id = ?
		ORDER BY is_shared ASC, name ASC
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Person
	for rows.Next() {
		var p domain.Person
		var createdAt string
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.Name, &p.Color, &p.IsShared, &createdAt); err != nil {
			return nil, err
		}
		if p.CreatedAt, err = parseTime(createdAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) UpdatePerson(ctx context.Context, p *domain.Person) error {
	p.Name = strings.TrimSpace(p.Name)
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE persons
		SET name = ?, color = ?, is_shared = ?
		WHERE workspace_id = ? AND id = ?
	`), p.Name, p.Color, p.IsShared, p.WorkspaceID, p.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeletePerson(ctx context.Context, workspaceID, id string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM persons WHERE workspace_id = ? AND id = ?`), workspaceID, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------- Filtered Accounts, Contracts & Transaction Patch ----------------

func (s *Store) ListAccountsFiltered(ctx context.Context, workspaceID, personID string) ([]domain.Account, error) {
	var rows *sql.Rows
	var err error
	if strings.TrimSpace(personID) != "" {
		rows, err = s.db.QueryContext(ctx, s.rebind(`
			SELECT id, workspace_id, connection_id, external_id, name,
			       iban_masked, iban_hash, account_type, currency,
			       balance_minor, balance_updated_at, person_id, created_at, updated_at
			FROM accounts
			WHERE workspace_id = ? AND person_id = ?
			ORDER BY created_at ASC, name ASC
		`), workspaceID, strings.TrimSpace(personID))
	} else {
		rows, err = s.db.QueryContext(ctx, s.rebind(`
			SELECT id, workspace_id, connection_id, external_id, name,
			       iban_masked, iban_hash, account_type, currency,
			       balance_minor, balance_updated_at, person_id, created_at, updated_at
			FROM accounts
			WHERE workspace_id = ?
			ORDER BY created_at ASC, name ASC
		`), workspaceID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Account
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (s *Store) UpdateAccountMetadata(ctx context.Context, workspaceID, accountID string, name, accountType, personID *string) error {
	existing, err := s.GetAccount(ctx, workspaceID, accountID)
	if err != nil {
		return err
	}
	if name != nil && strings.TrimSpace(*name) != "" {
		existing.Name = strings.TrimSpace(*name)
	}
	if accountType != nil && strings.TrimSpace(*accountType) != "" {
		existing.AccountType = strings.TrimSpace(*accountType)
	}
	if personID != nil {
		if strings.TrimSpace(*personID) == "" {
			existing.PersonID = nil
		} else {
			v := strings.TrimSpace(*personID)
			existing.PersonID = &v
		}
	}
	existing.UpdatedAt = time.Now().UTC()

	_, err = s.db.ExecContext(ctx, s.rebind(`
		UPDATE accounts
		SET name = ?, account_type = ?, person_id = ?, updated_at = ?
		WHERE workspace_id = ? AND id = ?
	`), existing.Name, existing.AccountType, nullStringPtr(existing.PersonID), formatTime(existing.UpdatedAt), workspaceID, accountID)
	return err
}

func (s *Store) ListContractsFiltered(ctx context.Context, workspaceID, personID string) ([]domain.Contract, error) {
	var rows *sql.Rows
	var err error
	if strings.TrimSpace(personID) != "" {
		rows, err = s.db.QueryContext(ctx, s.rebind(`
			SELECT id, workspace_id, name, provider_name, category_id, person_id,
			       amount_minor, previous_amount_minor, currency, interval, interval_days,
			       next_due_date, cancellation_notice_days, renewal_date,
			       confidence_score, detection_source, status, created_at, updated_at
			FROM contracts
			WHERE workspace_id = ? AND person_id = ?
			ORDER BY status ASC, name ASC
		`), workspaceID, strings.TrimSpace(personID))
	} else {
		rows, err = s.db.QueryContext(ctx, s.rebind(`
			SELECT id, workspace_id, name, provider_name, category_id, person_id,
			       amount_minor, previous_amount_minor, currency, interval, interval_days,
			       next_due_date, cancellation_notice_days, renewal_date,
			       confidence_score, detection_source, status, created_at, updated_at
			FROM contracts
			WHERE workspace_id = ?
			ORDER BY status ASC, name ASC
		`), workspaceID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Contract
	for rows.Next() {
		c, err := scanContract(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

func (s *Store) UpdateTransactionPatch(ctx context.Context, workspaceID, txID string, patch TransactionPatch) error {
	existing, err := s.GetTransaction(ctx, workspaceID, txID)
	if err != nil {
		return err
	}
	if patch.CategoryID != nil {
		if strings.TrimSpace(*patch.CategoryID) == "" {
			existing.CategoryID = nil
		} else {
			v := strings.TrimSpace(*patch.CategoryID)
			existing.CategoryID = &v
		}
	}
	if patch.ContractID != nil {
		if strings.TrimSpace(*patch.ContractID) == "" {
			existing.ContractID = nil
		} else {
			v := strings.TrimSpace(*patch.ContractID)
			existing.ContractID = &v
		}
	}
	if patch.PersonID != nil {
		if strings.TrimSpace(*patch.PersonID) == "" {
			existing.PersonID = nil
		} else {
			v := strings.TrimSpace(*patch.PersonID)
			existing.PersonID = &v
		}
	}
	if patch.CounterpartyName != nil && strings.TrimSpace(*patch.CounterpartyName) != "" {
		existing.CounterpartyName = strings.TrimSpace(*patch.CounterpartyName)
	}
	if patch.IsInternalTransfer != nil {
		existing.IsInternalTransfer = *patch.IsInternalTransfer
	}
	existing.UpdatedAt = time.Now().UTC()

	_, err = s.db.ExecContext(ctx, s.rebind(`
		UPDATE transactions
		SET category_id = ?, contract_id = ?, person_id = ?, counterparty_name = ?,
		    is_internal_transfer = ?, updated_at = ?
		WHERE workspace_id = ? AND id = ?
	`), nullStringPtr(existing.CategoryID), nullStringPtr(existing.ContractID), nullStringPtr(existing.PersonID),
		existing.CounterpartyName, existing.IsInternalTransfer, formatTime(existing.UpdatedAt),
		workspaceID, txID)
	return err
}

// ---------------- Enable Banking Apps (Reusable Encrypted Credentials) ----------------

func (s *Store) CreateEnableBankingApp(ctx context.Context, app *domain.EnableBankingApp) error {
	now := time.Now().UTC()
	if app.ID == "" {
		app.ID = uuid.NewString()
	}
	if app.CreatedAt.IsZero() {
		app.CreatedAt = now
	}
	app.UpdatedAt = now
	app.HasPrivateKey = app.EncryptedPrivateKey != ""

	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO enable_banking_apps (
			id, workspace_id, name, app_id, certificate_pem,
			encrypted_private_key, redirect_url, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), app.ID, app.WorkspaceID, app.Name, app.AppID, app.CertificatePEM,
		app.EncryptedPrivateKey, app.RedirectURL, formatTime(app.CreatedAt), formatTime(app.UpdatedAt))
	return err
}

func (s *Store) GetEnableBankingApp(ctx context.Context, workspaceID, id string) (*domain.EnableBankingApp, error) {
	row := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, workspace_id, name, app_id, certificate_pem,
		       encrypted_private_key, redirect_url, created_at, updated_at
		FROM enable_banking_apps
		WHERE workspace_id = ? AND id = ?
	`), workspaceID, id)
	return scanEnableBankingApp(row)
}

func (s *Store) ListEnableBankingApps(ctx context.Context, workspaceID string) ([]domain.EnableBankingApp, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, workspace_id, name, app_id, certificate_pem,
		       encrypted_private_key, redirect_url, created_at, updated_at
		FROM enable_banking_apps
		WHERE workspace_id = ?
		ORDER BY updated_at DESC, created_at DESC
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.EnableBankingApp
	for rows.Next() {
		app, err := scanEnableBankingApp(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *app)
	}
	return out, rows.Err()
}

func (s *Store) UpdateEnableBankingApp(ctx context.Context, app *domain.EnableBankingApp) error {
	app.UpdatedAt = time.Now().UTC()
	app.HasPrivateKey = app.EncryptedPrivateKey != ""
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE enable_banking_apps
		SET name = ?, app_id = ?, certificate_pem = ?, encrypted_private_key = ?,
		    redirect_url = ?, updated_at = ?
		WHERE workspace_id = ? AND id = ?
	`), app.Name, app.AppID, app.CertificatePEM, app.EncryptedPrivateKey,
		app.RedirectURL, formatTime(app.UpdatedAt), app.WorkspaceID, app.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteEnableBankingApp(ctx context.Context, workspaceID, id string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`
		DELETE FROM enable_banking_apps WHERE workspace_id = ? AND id = ?
	`), workspaceID, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func scanEnableBankingApp(sc interface{ Scan(dest ...any) error }) (*domain.EnableBankingApp, error) {
	var app domain.EnableBankingApp
	var createdAt, updatedAt string
	err := sc.Scan(
		&app.ID, &app.WorkspaceID, &app.Name, &app.AppID, &app.CertificatePEM,
		&app.EncryptedPrivateKey, &app.RedirectURL, &createdAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	app.HasPrivateKey = app.EncryptedPrivateKey != ""
	if app.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, err
	}
	app.UpdatedAt, err = parseTime(updatedAt)
	return &app, err
}

// ---------------- Account Merge & IBAN Matching ----------------

func (s *Store) ListAccountMergeSuggestions(ctx context.Context, workspaceID string) ([]domain.AccountMergeSuggestion, error) {
	accts, err := s.ListAccounts(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	conns, err := s.ListConnections(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	connProvider := make(map[string]string, len(conns))
	for _, c := range conns {
		connProvider[c.ID] = c.Provider
	}

	txCounts := make(map[string]int, len(accts))
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT account_id, COUNT(*)
		FROM transactions
		WHERE workspace_id = ?
		GROUP BY account_id
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var accID string
		var cnt int
		if err := rows.Scan(&accID, &cnt); err != nil {
			return nil, err
		}
		txCounts[accID] = cnt
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	byIBAN := make(map[string][]domain.Account)
	for _, a := range accts {
		if strings.TrimSpace(a.IBANHash) == "" {
			continue
		}
		byIBAN[a.IBANHash] = append(byIBAN[a.IBANHash], a)
	}

	var suggestions []domain.AccountMergeSuggestion
	for _, group := range byIBAN {
		if len(group) < 2 {
			continue
		}
		// Pick the live bank account (non-import) as target; fall back to newest account.
		targetIdx := 0
		foundLive := false
		for i, a := range group {
			prov := connProvider[a.ConnectionID]
			if prov != "" && prov != "manual_import" && prov != "finanzguru_xlsx" && prov != "csv_import" {
				targetIdx = i
				foundLive = true
				break
			}
		}
		if !foundLive {
			// Pick the account with the latest update timestamp as target.
			for i := 1; i < len(group); i++ {
				if group[i].UpdatedAt.After(group[targetIdx].UpdatedAt) {
					targetIdx = i
				}
			}
		}
		target := group[targetIdx]
		for i, src := range group {
			if i == targetIdx {
				continue
			}
			suggestions = append(suggestions, domain.AccountMergeSuggestion{
				SourceAccount:  src,
				TargetAccount:  target,
				SourceProvider: connProvider[src.ConnectionID],
				TargetProvider: connProvider[target.ConnectionID],
				SourceTxCount:  txCounts[src.ID],
				TargetTxCount:  txCounts[target.ID],
				MatchReason:    "iban_hash",
			})
		}
	}
	return suggestions, nil
}

// MergeAccounts transfers transactions from sourceAccountID into targetAccountID atomically,
// deduplicating exact dedup_hash matches and overlapping date+amount+counterparty entries,
// preserving the target account's live balance, and deleting the emptied source account.
func (s *Store) MergeAccounts(
	ctx context.Context,
	workspaceID, sourceAccountID, targetAccountID string,
	dryRun bool,
	reencrypt ReencryptFunc,
) (*domain.AccountMergeResult, error) {
	if sourceAccountID == "" || targetAccountID == "" {
		return nil, errors.New("source_account_id and target_account_id are required")
	}
	if sourceAccountID == targetAccountID {
		return nil, errors.New("source and target accounts must be different")
	}

	srcAcct, err := s.GetAccount(ctx, workspaceID, sourceAccountID)
	if err != nil {
		return nil, fmt.Errorf("source account: %w", err)
	}
	dstAcct, err := s.GetAccount(ctx, workspaceID, targetAccountID)
	if err != nil {
		return nil, fmt.Errorf("target account: %w", err)
	}
	if srcAcct.Currency != "" && dstAcct.Currency != "" && !strings.EqualFold(srcAcct.Currency, dstAcct.Currency) {
		return nil, fmt.Errorf("cannot merge accounts with different currencies (%s vs %s)", srcAcct.Currency, dstAcct.Currency)
	}

	srcTxs, err := s.ListTransactions(ctx, domain.TransactionFilter{
		WorkspaceID: workspaceID,
		AccountID:   sourceAccountID,
		Unlimited:   true,
	})
	if err != nil {
		return nil, err
	}
	dstTxs, err := s.ListTransactions(ctx, domain.TransactionFilter{
		WorkspaceID: workspaceID,
		AccountID:   targetAccountID,
		Unlimited:   true,
	})
	if err != nil {
		return nil, err
	}

	dstDedupSet := make(map[string]int, len(dstTxs))
	dstExtSet := make(map[string]int, len(dstTxs))
	dstUsed := make([]bool, len(dstTxs))
	for i, dt := range dstTxs {
		dstDedupSet[dt.DedupHash] = i
		if ext := strings.TrimSpace(dt.ExternalID); ext != "" {
			dstExtSet[ext] = i
		}
	}

	type mergeAction struct {
		srcTx      domain.Transaction
		dupTarget  *domain.Transaction
		newDedup   string
		newRawEnc  string
	}
	var actions []mergeAction
	moved := 0
	deduped := 0

	oldRawAAD := fmt.Sprintf("workspace:%s:account:%s", workspaceID, sourceAccountID)
	newRawAAD := fmt.Sprintf("workspace:%s:account:%s", workspaceID, targetAccountID)

	for _, stx := range srcTxs {
		matchIdx := -1
		if idx, ok := dstDedupSet[stx.DedupHash]; ok && !dstUsed[idx] {
			matchIdx = idx
		} else if ext := strings.TrimSpace(stx.ExternalID); ext != "" {
			if idx, ok := dstExtSet[ext]; ok && !dstUsed[idx] {
				matchIdx = idx
			}
		} else {
			// Overlap matching: same booking date (day), exact minor amount, currency, and compatible counterparty.
			srcDay := stx.BookingDate.UTC().Format("2006-01-02")
			srcCP := normalizeMergeText(stx.CounterpartyName)
			for i, dt := range dstTxs {
				if dstUsed[i] {
					continue
				}
				if dt.AmountMinor != stx.AmountMinor || !strings.EqualFold(dt.Currency, stx.Currency) {
					continue
				}
				if dt.BookingDate.UTC().Format("2006-01-02") != srcDay {
					continue
				}
				dstCP := normalizeMergeText(dt.CounterpartyName)
				if counterpartiesCompatible(srcCP, dstCP) {
					matchIdx = i
					break
				}
			}
		}

		if matchIdx >= 0 {
			dstUsed[matchIdx] = true
			deduped++
			dt := dstTxs[matchIdx]
			actions = append(actions, mergeAction{srcTx: stx, dupTarget: &dt})
			continue
		}

		moved++
		newHash := stx.DedupHash
		if _, exists := dstDedupSet[newHash]; exists {
			h := sha256.Sum256([]byte("merged|" + targetAccountID + "|" + stx.ID + "|" + stx.DedupHash))
			newHash = hex.EncodeToString(h[:])
		}
		dstDedupSet[newHash] = -1

		newRaw := stx.RawPayloadEncrypted
		if newRaw != "" && reencrypt != nil {
			reenc, err := reencrypt(newRaw, oldRawAAD, newRawAAD)
			if err != nil {
				return nil, fmt.Errorf("re-encrypt transaction payload: %w", err)
			}
			newRaw = reenc
		}
		actions = append(actions, mergeAction{
			srcTx:     stx,
			newDedup:  newHash,
			newRawEnc: newRaw,
		})
	}

	res := &domain.AccountMergeResult{
		SourceAccountID:          sourceAccountID,
		TargetAccountID:          targetAccountID,
		TransactionsMoved:        moved,
		TransactionsDeduplicated: deduped,
		SourceDeleted:            !dryRun,
		DryRun:                   dryRun,
	}
	if dryRun {
		return res, nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	nowStr := formatTime(time.Now().UTC())

	for _, act := range actions {
		if act.dupTarget != nil {
			// Preserve user classification from historical import when target lacks it.
			needUpdate := false
			catID := act.dupTarget.CategoryID
			if catID == nil && act.srcTx.CategoryID != nil {
				catID = act.srcTx.CategoryID
				needUpdate = true
			}
			contractID := act.dupTarget.ContractID
			if contractID == nil && act.srcTx.ContractID != nil {
				contractID = act.srcTx.ContractID
				needUpdate = true
			}
			personID := act.dupTarget.PersonID
			if personID == nil && act.srcTx.PersonID != nil {
				personID = act.srcTx.PersonID
				needUpdate = true
			}
			if needUpdate {
				if _, err := tx.ExecContext(ctx, s.rebind(`
					UPDATE transactions
					SET category_id = ?, contract_id = ?, person_id = ?, updated_at = ?
					WHERE workspace_id = ? AND id = ?
				`), nullStringPtr(catID), nullStringPtr(contractID), nullStringPtr(personID), nowStr, workspaceID, act.dupTarget.ID); err != nil {
					_ = tx.Rollback()
					return nil, err
				}
			}
			if _, err := tx.ExecContext(ctx, s.rebind(`
				DELETE FROM transactions WHERE workspace_id = ? AND id = ?
			`), workspaceID, act.srcTx.ID); err != nil {
				_ = tx.Rollback()
				return nil, err
			}
			continue
		}

		if _, err := tx.ExecContext(ctx, s.rebind(`
			UPDATE transactions
			SET account_id = ?, dedup_hash = ?, raw_payload_encrypted = ?, updated_at = ?
			WHERE workspace_id = ? AND id = ?
		`), targetAccountID, act.newDedup, act.newRawEnc, nowStr, workspaceID, act.srcTx.ID); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
	}

	// Inherit person assignment on target account if target doesn't have one yet.
	if dstAcct.PersonID == nil && srcAcct.PersonID != nil {
		if _, err := tx.ExecContext(ctx, s.rebind(`
			UPDATE accounts SET person_id = ?, updated_at = ? WHERE workspace_id = ? AND id = ?
		`), nullStringPtr(srcAcct.PersonID), nowStr, workspaceID, targetAccountID); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
	}

	// Delete the emptied source account atomically.
	if _, err := tx.ExecContext(ctx, s.rebind(`
		DELETE FROM accounts WHERE workspace_id = ? AND id = ?
	`), workspaceID, sourceAccountID); err != nil {
		_ = tx.Rollback()
		return nil, err
	}

	// Clean up orphaned manual_import connection if it has zero remaining accounts.
	var remaining int
	if err := tx.QueryRowContext(ctx, s.rebind(`
		SELECT COUNT(*) FROM accounts WHERE connection_id = ?
	`), srcAcct.ConnectionID).Scan(&remaining); err == nil && remaining == 0 {
		_, _ = tx.ExecContext(ctx, s.rebind(`
			DELETE FROM connections WHERE workspace_id = ? AND id = ? AND provider = 'manual_import'
		`), workspaceID, srcAcct.ConnectionID)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return res, nil
}

func normalizeMergeText(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}

func counterpartiesCompatible(a, b string) bool {
	if a == "" || b == "" {
		return true
	}
	if a == b {
		return true
	}
	if len(a) >= 4 && strings.Contains(b, a) {
		return true
	}
	if len(b) >= 4 && strings.Contains(a, b) {
		return true
	}
	return false
}

// ---------------- Cross-Workspace Transfer (with AAD Re-Encryption) ----------------

// MoveConnectionToWorkspace atomically moves a connection and all its accounts & transactions
// from srcWorkspaceID to dstWorkspaceID, updating encrypted_config with new workspace AAD
// and re-encrypting any per-transaction encrypted raw payloads.
func (s *Store) MoveConnectionToWorkspace(
	ctx context.Context,
	srcWorkspaceID, connectionID, dstWorkspaceID string,
	reencrypt ReencryptFunc,
) error {
	if srcWorkspaceID == dstWorkspaceID {
		return errors.New("source and target workspace must be different")
	}
	conn, err := s.GetConnection(ctx, srcWorkspaceID, connectionID)
	if err != nil {
		return err
	}

	newEncConfig := conn.EncryptedConfig
	if newEncConfig != "" {
		if reencrypt == nil {
			return errors.New("vault re-encryption callback required to move encrypted connection")
		}
		oldAAD := fmt.Sprintf("workspace:%s:connection:%s", srcWorkspaceID, conn.ID)
		newAAD := fmt.Sprintf("workspace:%s:connection:%s", dstWorkspaceID, conn.ID)
		newEncConfig, err = reencrypt(conn.EncryptedConfig, oldAAD, newAAD)
		if err != nil {
			return fmt.Errorf("re-encrypt connection config: %w", err)
		}
	}

	// Preload accounts and any transactions with encrypted raw payloads for AAD re-encryption.
	allAccts, err := s.ListAccounts(ctx, srcWorkspaceID)
	if err != nil {
		return err
	}
	var acctIDs []string
	for _, a := range allAccts {
		if a.ConnectionID == connectionID {
			acctIDs = append(acctIDs, a.ID)
		}
	}

	type rawReenc struct {
		txID   string
		newEnc string
	}
	var rawUpdates []rawReenc
	for _, acctID := range acctIDs {
		txs, err := s.ListTransactions(ctx, domain.TransactionFilter{
			WorkspaceID: srcWorkspaceID,
			AccountID:   acctID,
			Unlimited:   true,
		})
		if err != nil {
			return err
		}
		oldRawAAD := fmt.Sprintf("workspace:%s:account:%s", srcWorkspaceID, acctID)
		newRawAAD := fmt.Sprintf("workspace:%s:account:%s", dstWorkspaceID, acctID)
		for _, t := range txs {
			if t.RawPayloadEncrypted != "" && reencrypt != nil {
				enc, err := reencrypt(t.RawPayloadEncrypted, oldRawAAD, newRawAAD)
				if err != nil {
					return fmt.Errorf("re-encrypt transaction payload: %w", err)
				}
				rawUpdates = append(rawUpdates, rawReenc{txID: t.ID, newEnc: enc})
			}
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	nowStr := formatTime(time.Now().UTC())

	if _, err := tx.ExecContext(ctx, s.rebind(`
		UPDATE connections
		SET workspace_id = ?, encrypted_config = ?, updated_at = ?
		WHERE workspace_id = ? AND id = ?
	`), dstWorkspaceID, newEncConfig, nowStr, srcWorkspaceID, connectionID); err != nil {
		_ = tx.Rollback()
		return err
	}

	if _, err := tx.ExecContext(ctx, s.rebind(`
		UPDATE oauth_states
		SET workspace_id = ?
		WHERE workspace_id = ? AND connection_id = ?
	`), dstWorkspaceID, srcWorkspaceID, connectionID); err != nil {
		_ = tx.Rollback()
		return err
	}

	if _, err := tx.ExecContext(ctx, s.rebind(`
		UPDATE accounts
		SET workspace_id = ?, person_id = NULL, updated_at = ?
		WHERE workspace_id = ? AND connection_id = ?
	`), dstWorkspaceID, nowStr, srcWorkspaceID, connectionID); err != nil {
		_ = tx.Rollback()
		return err
	}

	for _, acctID := range acctIDs {
		if _, err := tx.ExecContext(ctx, s.rebind(`
			UPDATE transactions
			SET workspace_id = ?, category_id = NULL, contract_id = NULL, person_id = NULL, updated_at = ?
			WHERE workspace_id = ? AND account_id = ?
		`), dstWorkspaceID, nowStr, srcWorkspaceID, acctID); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	for _, u := range rawUpdates {
		if _, err := tx.ExecContext(ctx, s.rebind(`
			UPDATE transactions
			SET raw_payload_encrypted = ?, updated_at = ?
			WHERE workspace_id = ? AND id = ?
		`), u.newEnc, nowStr, dstWorkspaceID, u.txID); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	return tx.Commit()
}

// MoveAccountToWorkspace moves a single account (and its transactions) into dstWorkspaceID
// without cloning its bank connection (preventing duplicate OAuth sessions and duplicate synced accounts).
// If no accounts remain in the connection's previous workspace after the move, the connection itself
// is atomically relocated to dstWorkspaceID with AES-256-GCM AAD re-encryption.
func (s *Store) MoveAccountToWorkspace(
	ctx context.Context,
	srcWorkspaceID, accountID, dstWorkspaceID string,
	reencrypt ReencryptFunc,
) error {
	if srcWorkspaceID == dstWorkspaceID {
		return errors.New("source and target workspace must be different")
	}
	acct, err := s.GetAccount(ctx, srcWorkspaceID, accountID)
	if err != nil {
		return err
	}

	// Look up owning connection by ID (it may live in another workspace if sibling accounts were split).
	connRow := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, workspace_id, provider, name, status,
		       consent_expires_at, encrypted_config, last_sync_at, created_at, updated_at
		FROM connections
		WHERE id = ?
	`), acct.ConnectionID)
	conn, err := scanConnection(connRow)
	if err != nil {
		return err
	}

	// Count other accounts on the same connection that still live in conn.WorkspaceID.
	var remainingInConnWS int
	if err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT COUNT(*) FROM accounts
		WHERE connection_id = ? AND workspace_id = ? AND id <> ?
	`), conn.ID, conn.WorkspaceID, accountID).Scan(&remainingInConnWS); err != nil {
		return err
	}

	// Relocate the connection itself when no accounts remain in its current workspace.
	moveConn := conn.WorkspaceID != dstWorkspaceID && remainingInConnWS == 0
	newConnEncConfig := conn.EncryptedConfig
	if moveConn && conn.EncryptedConfig != "" {
		if reencrypt == nil {
			return errors.New("vault re-encryption callback required to move encrypted connection")
		}
		oldAAD := fmt.Sprintf("workspace:%s:connection:%s", conn.WorkspaceID, conn.ID)
		newAAD := fmt.Sprintf("workspace:%s:connection:%s", dstWorkspaceID, conn.ID)
		newConnEncConfig, err = reencrypt(conn.EncryptedConfig, oldAAD, newAAD)
		if err != nil {
			return fmt.Errorf("re-encrypt connection config: %w", err)
		}
	}

	// Re-encrypt transaction raw payloads if present.
	txs, err := s.ListTransactions(ctx, domain.TransactionFilter{
		WorkspaceID: srcWorkspaceID,
		AccountID:   accountID,
		Unlimited:   true,
	})
	if err != nil {
		return err
	}
	oldRawAAD := fmt.Sprintf("workspace:%s:account:%s", srcWorkspaceID, accountID)
	newRawAAD := fmt.Sprintf("workspace:%s:account:%s", dstWorkspaceID, accountID)
	type rawReenc struct {
		txID   string
		newEnc string
	}
	var rawUpdates []rawReenc
	for _, t := range txs {
		if t.RawPayloadEncrypted != "" && reencrypt != nil {
			enc, err := reencrypt(t.RawPayloadEncrypted, oldRawAAD, newRawAAD)
			if err != nil {
				return fmt.Errorf("re-encrypt transaction payload: %w", err)
			}
			rawUpdates = append(rawUpdates, rawReenc{txID: t.ID, newEnc: enc})
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	nowStr := formatTime(time.Now().UTC())

	if moveConn {
		if _, err := tx.ExecContext(ctx, s.rebind(`
			UPDATE connections
			SET workspace_id = ?, encrypted_config = ?, updated_at = ?
			WHERE workspace_id = ? AND id = ?
		`), dstWorkspaceID, newConnEncConfig, nowStr, conn.WorkspaceID, conn.ID); err != nil {
			_ = tx.Rollback()
			return err
		}
		if _, err := tx.ExecContext(ctx, s.rebind(`
			UPDATE oauth_states
			SET workspace_id = ?
			WHERE workspace_id = ? AND connection_id = ?
		`), dstWorkspaceID, conn.WorkspaceID, conn.ID); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	if _, err := tx.ExecContext(ctx, s.rebind(`
		UPDATE accounts
		SET workspace_id = ?, person_id = NULL, updated_at = ?
		WHERE workspace_id = ? AND id = ?
	`), dstWorkspaceID, nowStr, srcWorkspaceID, accountID); err != nil {
		_ = tx.Rollback()
		return err
	}

	if _, err := tx.ExecContext(ctx, s.rebind(`
		UPDATE transactions
		SET workspace_id = ?, category_id = NULL, contract_id = NULL, person_id = NULL, updated_at = ?
		WHERE workspace_id = ? AND account_id = ?
	`), dstWorkspaceID, nowStr, srcWorkspaceID, accountID); err != nil {
		_ = tx.Rollback()
		return err
	}

	for _, u := range rawUpdates {
		if _, err := tx.ExecContext(ctx, s.rebind(`
			UPDATE transactions
			SET raw_payload_encrypted = ?, updated_at = ?
			WHERE workspace_id = ? AND id = ?
		`), u.newEnc, nowStr, dstWorkspaceID, u.txID); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	return tx.Commit()
}
