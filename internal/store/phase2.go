package store

import (
	"context"
	"database/sql"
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
	p.ShortName = strings.TrimSpace(p.ShortName)
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO persons (id, workspace_id, name, short_name, color, is_shared, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`), p.ID, p.WorkspaceID, p.Name, p.ShortName, p.Color, p.IsShared, formatTime(p.CreatedAt))
	return err
}

func (s *Store) GetPerson(ctx context.Context, workspaceID, id string) (*domain.Person, error) {
	var p domain.Person
	var createdAt string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, workspace_id, name, short_name, color, is_shared, created_at
		FROM persons
		WHERE workspace_id = ? AND id = ?
	`), workspaceID, id).Scan(&p.ID, &p.WorkspaceID, &p.Name, &p.ShortName, &p.Color, &p.IsShared, &createdAt)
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
		SELECT id, workspace_id, name, short_name, color, is_shared, created_at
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
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.Name, &p.ShortName, &p.Color, &p.IsShared, &createdAt); err != nil {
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
	p.ShortName = strings.TrimSpace(p.ShortName)
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE persons
		SET name = ?, short_name = ?, color = ?, is_shared = ?
		WHERE workspace_id = ? AND id = ?
	`), p.Name, p.ShortName, p.Color, p.IsShared, p.WorkspaceID, p.ID)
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

// ListAccountsFiltered lists the workspace's accounts as users see them: accounts linked
// into a primary are left out (their history shows under the primary).
func (s *Store) ListAccountsFiltered(ctx context.Context, workspaceID, personID string) ([]domain.Account, error) {
	out, err := s.listAccounts(ctx, workspaceID, personID, false)
	if err != nil {
		return nil, err
	}
	if err := s.fillAccountLinks(ctx, workspaceID, out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAccountsWithLinked lists every account of the workspace, linked sources included.
func (s *Store) ListAccountsWithLinked(ctx context.Context, workspaceID string) ([]domain.Account, error) {
	return s.listAccounts(ctx, workspaceID, "", true)
}

func (s *Store) listAccounts(ctx context.Context, workspaceID, personID string, includeLinked bool) ([]domain.Account, error) {
	var rows *sql.Rows
	var err error
	if strings.TrimSpace(personID) != "" {
		rows, err = s.db.QueryContext(ctx, s.rebind(`
			SELECT id, workspace_id, connection_id, external_id, name,
			       iban_masked, iban_hash, identity_hash, account_type, currency,
			       balance_minor, balance_updated_at, person_id, created_at, updated_at,
			       bank_name, product, nickname, hidden, sort_order, group_name,
			       linked_account_id, link_locked
			FROM accounts
			WHERE workspace_id = ? AND person_id = ? AND linked_account_id IS NULL
			ORDER BY sort_order ASC, created_at ASC, name ASC
		`), workspaceID, strings.TrimSpace(personID))
	} else {
		rows, err = s.db.QueryContext(ctx, s.rebind(`
			SELECT id, workspace_id, connection_id, external_id, name,
			       iban_masked, iban_hash, identity_hash, account_type, currency,
			       balance_minor, balance_updated_at, person_id, created_at, updated_at,
			       bank_name, product, nickname, hidden, sort_order, group_name,
			       linked_account_id, link_locked
			FROM accounts
			WHERE workspace_id = ? AND (linked_account_id IS NULL OR ? = TRUE)
			ORDER BY sort_order ASC, created_at ASC, name ASC
		`), workspaceID, includeLinked)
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	if err := s.fillLastTransactionDates(ctx, out); err != nil {
		return nil, err
	}
	if err := s.fillBankLogos(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// AccountPatch lists the user-editable account fields; nil fields stay unchanged.
type AccountPatch struct {
	Name        *string
	Nickname    *string // empty string clears the nickname
	AccountType *string
	PersonID    *string // empty string clears the assignment
	Hidden      *bool
	GroupName   *string // empty string returns the account to its derived group
}

func (s *Store) UpdateAccountMetadata(ctx context.Context, workspaceID, accountID string, patch AccountPatch) error {
	existing, err := s.GetAccount(ctx, workspaceID, accountID)
	if err != nil {
		return err
	}
	if patch.Name != nil && strings.TrimSpace(*patch.Name) != "" {
		existing.Name = strings.TrimSpace(*patch.Name)
	}
	if patch.Nickname != nil {
		existing.Nickname = strings.TrimSpace(*patch.Nickname)
	}
	if patch.AccountType != nil && strings.TrimSpace(*patch.AccountType) != "" {
		existing.AccountType = strings.TrimSpace(*patch.AccountType)
	}
	if patch.PersonID != nil {
		if strings.TrimSpace(*patch.PersonID) == "" {
			existing.PersonID = nil
		} else {
			v := strings.TrimSpace(*patch.PersonID)
			existing.PersonID = &v
		}
	}
	if patch.Hidden != nil {
		existing.Hidden = *patch.Hidden
	}
	if patch.GroupName != nil {
		g := strings.TrimSpace(*patch.GroupName)
		if len([]rune(g)) > 40 {
			g = string([]rune(g)[:40])
		}
		existing.GroupName = g
	}
	existing.UpdatedAt = time.Now().UTC()

	_, err = s.db.ExecContext(ctx, s.rebind(`
		UPDATE accounts
		SET name = ?, nickname = ?, account_type = ?, person_id = ?, hidden = ?, group_name = ?, updated_at = ?
		WHERE workspace_id = ? AND id = ?
	`), existing.Name, existing.Nickname, existing.AccountType, nullStringPtr(existing.PersonID), existing.Hidden, existing.GroupName,
		formatTime(existing.UpdatedAt), workspaceID, accountID)
	return err
}

// ReorderAccounts stores the user's manual account order: accountIDs[i] gets sort_order i.
// Accounts of the workspace that are not listed keep their order after the listed ones.
func (s *Store) ReorderAccounts(ctx context.Context, workspaceID string, accountIDs []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE accounts SET sort_order = ? WHERE workspace_id = ?`),
		len(accountIDs), workspaceID); err != nil {
		return err
	}
	for i, id := range accountIDs {
		res, err := tx.ExecContext(ctx, s.rebind(`UPDATE accounts SET sort_order = ? WHERE workspace_id = ? AND id = ?`),
			i, workspaceID, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
	}
	return tx.Commit()
}

func (s *Store) ListContractsFiltered(ctx context.Context, workspaceID, personID string) ([]domain.Contract, error) {
	var rows *sql.Rows
	var err error
	if strings.TrimSpace(personID) != "" {
		rows, err = s.db.QueryContext(ctx, s.rebind(`
			SELECT id, workspace_id, name, provider_name, category_id, person_id,
			       amount_minor, previous_amount_minor, currency, interval, interval_days,
			       next_due_date, cancellation_notice_days, renewal_date,
			       confidence_score, detection_source, status, created_at, updated_at, kind
			FROM contracts
			WHERE workspace_id = ? AND person_id = ?
			ORDER BY status ASC, name ASC
		`), workspaceID, strings.TrimSpace(personID))
	} else {
		rows, err = s.db.QueryContext(ctx, s.rebind(`
			SELECT id, workspace_id, name, provider_name, category_id, person_id,
			       amount_minor, previous_amount_minor, currency, interval, interval_days,
			       next_due_date, cancellation_notice_days, renewal_date,
			       confidence_score, detection_source, status, created_at, updated_at, kind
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

// GetEnableBankingAppForUser loads an Enable Banking app by ID if userID belongs to its owning workspace.
func (s *Store) GetEnableBankingAppForUser(ctx context.Context, userID, id string) (*domain.EnableBankingApp, error) {
	row := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT a.id, a.workspace_id, a.name, a.app_id, a.certificate_pem,
		       a.encrypted_private_key, a.redirect_url, a.created_at, a.updated_at
		FROM enable_banking_apps a
		INNER JOIN workspace_members m ON m.workspace_id = a.workspace_id
		WHERE m.user_id = ? AND a.id = ?
	`), userID, id)
	return scanEnableBankingApp(row)
}

// ListEnableBankingAppsForUser lists all Enable Banking apps across workspaces that userID belongs to,
// ordering apps from preferredWorkspaceID first so a single setup can be reused across workspaces.
func (s *Store) ListEnableBankingAppsForUser(ctx context.Context, userID, preferredWorkspaceID string) ([]domain.EnableBankingApp, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT a.id, a.workspace_id, a.name, a.app_id, a.certificate_pem,
		       a.encrypted_private_key, a.redirect_url, a.created_at, a.updated_at
		FROM enable_banking_apps a
		INNER JOIN workspace_members m ON m.workspace_id = a.workspace_id
		WHERE m.user_id = ?
		ORDER BY CASE WHEN a.workspace_id = ? THEN 0 ELSE 1 END ASC,
		         a.updated_at DESC, a.created_at DESC
	`), userID, preferredWorkspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.EnableBankingApp
	seenAppID := make(map[string]bool)
	for rows.Next() {
		app, err := scanEnableBankingApp(rows)
		if err != nil {
			return nil, err
		}
		key := strings.TrimSpace(app.AppID)
		if key != "" && seenAppID[key] {
			continue
		}
		if key != "" {
			seenAppID[key] = true
		}
		out = append(out, *app)
	}
	return out, rows.Err()
}

// ListAllEnableBankingConnections returns all enable_banking connections across workspaces (for startup backfill).
func (s *Store) ListAllEnableBankingConnections(ctx context.Context) ([]domain.Connection, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, workspace_id, provider, name, status,
		       consent_expires_at, encrypted_config, last_sync_at, created_at, updated_at
		FROM connections
		WHERE provider = 'enable_banking' AND encrypted_config <> ''
		ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Connection
	for rows.Next() {
		c, err := scanConnection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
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
	connName := make(map[string]string, len(conns))
	for _, c := range conns {
		connProvider[c.ID] = c.Provider
		connName[c.ID] = c.Name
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

	var suggestions []domain.AccountMergeSuggestion
	suggestedPairs := make(map[string]bool)
	suggestedAcct := make(map[string]bool)

	appendGroup := func(group []domain.Account, reason string) {
		if len(group) < 2 {
			return
		}
		targetIdx := 0
		foundLive := false
		for i, a := range group {
			prov := connProvider[a.ConnectionID]
			if prov != "" && !importProviders[prov] {
				targetIdx = i
				foundLive = true
				break
			}
		}
		if !foundLive {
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
			pairKey := src.ID + "->" + target.ID
			revKey := target.ID + "->" + src.ID
			if suggestedPairs[pairKey] || suggestedPairs[revKey] {
				continue
			}
			suggestedPairs[pairKey] = true
			suggestedAcct[src.ID] = true
			suggestedAcct[target.ID] = true
			suggestions = append(suggestions, domain.AccountMergeSuggestion{
				SourceAccount:  src,
				TargetAccount:  target,
				SourceProvider: connProvider[src.ConnectionID],
				TargetProvider: connProvider[target.ConnectionID],
				SourceTxCount:  txCounts[src.ID],
				TargetTxCount:  txCounts[target.ID],
				MatchReason:    reason,
			})
		}
	}

	// 1. Match accounts sharing the same HMAC-hashed IBAN + currency.
	byIBAN := make(map[string][]domain.Account)
	for _, a := range accts {
		if strings.TrimSpace(a.IBANHash) == "" || a.LinkLocked {
			continue
		}
		key := a.IBANHash + "|" + strings.ToUpper(a.Currency)
		byIBAN[key] = append(byIBAN[key], a)
	}
	for _, group := range byIBAN {
		appendGroup(group, "iban_hash")
	}

	// 2. Match non-IBAN accounts sharing the same HMAC-hashed identity + currency (e.g. PayPal e-mail).
	byIdentity := make(map[string][]domain.Account)
	for _, a := range accts {
		if strings.TrimSpace(a.IdentityHash) == "" || a.LinkLocked {
			continue
		}
		key := a.IdentityHash + "|" + strings.ToUpper(a.Currency)
		byIdentity[key] = append(byIdentity[key], a)
	}
	for _, group := range byIdentity {
		appendGroup(group, "identity_hash")
	}

	// 3. PayPal fallback: when a workspace has one unmatched PayPal import and one unmatched
	// live PayPal account in the same currency, suggest linking for user confirmation.
	paypalImportsByCur := make(map[string][]domain.Account)
	paypalLiveByCur := make(map[string][]domain.Account)
	for _, a := range accts {
		if suggestedAcct[a.ID] || a.LinkLocked || strings.TrimSpace(a.IBANHash) != "" {
			continue
		}
		isPayPal := strings.Contains(strings.ToLower(a.Name), "paypal") ||
			strings.Contains(strings.ToLower(a.BankName), "paypal") ||
			strings.Contains(strings.ToLower(connName[a.ConnectionID]), "paypal")
		if !isPayPal {
			continue
		}
		cur := strings.ToUpper(strings.TrimSpace(a.Currency))
		prov := connProvider[a.ConnectionID]
		if prov == "" || importProviders[prov] {
			paypalImportsByCur[cur] = append(paypalImportsByCur[cur], a)
		} else {
			paypalLiveByCur[cur] = append(paypalLiveByCur[cur], a)
		}
	}
	for cur, imports := range paypalImportsByCur {
		lives := paypalLiveByCur[cur]
		if len(imports) == 1 && len(lives) == 1 {
			appendGroup([]domain.Account{imports[0], lives[0]}, "paypal_provider")
		}
	}

	// 4. Amazon Visa (Openbank Pay / Zinia) fallback: when a workspace has one unmatched
	// historical Amazon Visa import and one unmatched live openbankpay account in the same
	// currency, suggest linking for user confirmation.
	amzImportsByCur := make(map[string][]domain.Account)
	amzLiveByCur := make(map[string][]domain.Account)
	for _, a := range accts {
		if suggestedAcct[a.ID] || a.LinkLocked || strings.TrimSpace(a.IBANHash) != "" {
			continue
		}
		prov := connProvider[a.ConnectionID]
		combined := strings.ToLower(a.Name + " " + a.BankName + " " + connName[a.ConnectionID])
		isAmazonVisa := prov == "openbankpay" ||
			strings.Contains(combined, "amazon visa") ||
			strings.Contains(combined, "openbank pay") ||
			strings.Contains(combined, "openbankpay") ||
			strings.Contains(combined, "zinia")
		if !isAmazonVisa {
			continue
		}
		cur := strings.ToUpper(strings.TrimSpace(a.Currency))
		if prov == "" || importProviders[prov] {
			amzImportsByCur[cur] = append(amzImportsByCur[cur], a)
		} else {
			amzLiveByCur[cur] = append(amzLiveByCur[cur], a)
		}
	}
	for cur, imports := range amzImportsByCur {
		lives := amzLiveByCur[cur]
		if len(imports) == 1 && len(lives) == 1 {
			appendGroup([]domain.Account{imports[0], lives[0]}, "amazon_visa_provider")
		}
	}

	return suggestions, nil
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
	allAccts, err := s.ListAccountsWithLinked(ctx, srcWorkspaceID)
	if err != nil {
		return err
	}
	var acctIDs []string
	for _, a := range allAccts {
		if a.ConnectionID == connectionID {
			acctIDs = append(acctIDs, a.ID)
		}
	}

	// Links and duplicate marks never span workspaces: split them before the move.
	if err := s.DetachLinks(ctx, srcWorkspaceID, acctIDs); err != nil {
		return err
	}

	type rawReenc struct {
		txID   string
		newEnc string
	}
	var rawUpdates []rawReenc
	for _, acctID := range acctIDs {
		txs, err := s.ListTransactions(ctx, domain.TransactionFilter{
			WorkspaceID:       srcWorkspaceID,
			AccountID:         acctID,
			ExactAccount:      true,
			IncludeDuplicates: true,
			Unlimited:         true,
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

	if err := tx.Commit(); err != nil {
		return err
	}
	return s.RefreshLinks(ctx, srcWorkspaceID, dstWorkspaceID)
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
	// Links and duplicate marks never span workspaces: split them before the move.
	if err := s.DetachLinks(ctx, srcWorkspaceID, []string{accountID}); err != nil {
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
		WorkspaceID:       srcWorkspaceID,
		AccountID:         accountID,
		ExactAccount:      true,
		IncludeDuplicates: true,
		Unlimited:         true,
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

	if err := tx.Commit(); err != nil {
		return err
	}
	return s.RefreshLinks(ctx, srcWorkspaceID, dstWorkspaceID)
}

// SetAccountBalance overwrites the stored balance of one account; the demo seed
// uses it to line balances up with the bookings it generated.
func (s *Store) SetAccountBalance(ctx context.Context, workspaceID, accountID string, balanceMinor int64) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE accounts SET balance_minor = ?, updated_at = ? WHERE workspace_id = ? AND id = ?
	`), balanceMinor, formatTime(time.Now().UTC()), workspaceID, accountID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
