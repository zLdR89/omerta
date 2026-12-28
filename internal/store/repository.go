package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/zLdR89/omerta/internal/merchants"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zLdR89/omerta/internal/banks"
	"github.com/zLdR89/omerta/internal/domain"
)

// ---------------- Users & Sessions ----------------

const userColumns = `id, email, password_hash, role, display_name, disabled_at, created_at`

func scanUser(sc rowScanner) (*domain.User, error) {
	var u domain.User
	var disabledAt sql.NullString
	var createdAt string
	err := sc.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.DisplayName, &disabledAt, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if u.DisabledAt, err = parseTimePtr(disabledAt); err != nil {
		return nil, err
	}
	u.CreatedAt, err = parseTime(createdAt)
	return &u, err
}

func (s *Store) CreateUser(ctx context.Context, u *domain.User) error {
	return insertUser(ctx, s.db, s.driver, u)
}

func insertUser(ctx context.Context, ex execer, driver string, u *domain.User) error {
	if u.ID == "" {
		u.ID = uuid.NewString()
	}
	if u.Role == "" {
		u.Role = "user"
	}
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now().UTC()
	}
	u.Email = strings.ToLower(strings.TrimSpace(u.Email))
	u.DisplayName = strings.TrimSpace(u.DisplayName)
	_, err := ex.ExecContext(ctx, RebindQuery(driver, `
		INSERT INTO users (`+userColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`), u.ID, u.Email, u.PasswordHash, u.Role, u.DisplayName, formatTimePtr(u.DisabledAt), formatTime(u.CreatedAt))
	return err
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	return scanUser(s.db.QueryRowContext(ctx, s.rebind(`SELECT `+userColumns+` FROM users WHERE email = ?`),
		strings.ToLower(strings.TrimSpace(email))))
}

func (s *Store) GetUserByID(ctx context.Context, id string) (*domain.User, error) {
	return scanUser(s.db.QueryRowContext(ctx, s.rebind(`SELECT `+userColumns+` FROM users WHERE id = ?`), id))
}

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&n)
	return n, err
}

func (s *Store) CreateSession(ctx context.Context, sess *domain.Session) error {
	if sess.ID == "" {
		sess.ID = uuid.NewString()
	}
	if sess.CreatedAt.IsZero() {
		sess.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO sessions (id, user_id, token_hash, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?)
	`), sess.ID, sess.UserID, sess.TokenHash, formatTime(sess.ExpiresAt), formatTime(sess.CreatedAt))
	return err
}

func (s *Store) GetSessionByHash(ctx context.Context, tokenHash string) (*domain.Session, error) {
	var sess domain.Session
	var expiresAt, createdAt string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, user_id, token_hash, expires_at, created_at
		FROM sessions WHERE token_hash = ?
	`), tokenHash).Scan(&sess.ID, &sess.UserID, &sess.TokenHash, &expiresAt, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if sess.ExpiresAt, err = parseTime(expiresAt); err != nil {
		return nil, err
	}
	sess.CreatedAt, err = parseTime(createdAt)
	return &sess, err
}

func (s *Store) DeleteSessionByHash(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, s.rebind("DELETE FROM sessions WHERE token_hash = ?"), tokenHash)
	return err
}

func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	_, err := s.db.ExecContext(ctx, s.rebind("DELETE FROM sessions WHERE expires_at <= ?"), formatTime(now))
	return err
}

// ---------------- Workspaces ----------------

func (s *Store) CreateWorkspace(ctx context.Context, ws *domain.Workspace, ownerUserID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := insertWorkspace(ctx, tx, s.driver, ws, ownerUserID); err != nil {
		return err
	}
	return tx.Commit()
}

func insertWorkspace(ctx context.Context, ex execer, driver string, ws *domain.Workspace, ownerUserID string) error {
	if ws.ID == "" {
		ws.ID = uuid.NewString()
	}
	if ws.Kind == "" {
		ws.Kind = "personal"
	}
	if ws.DefaultCurrency == "" {
		ws.DefaultCurrency = "EUR"
	}
	defaultAIFunctions(ws)
	if ws.CreatedAt.IsZero() {
		ws.CreatedAt = time.Now().UTC()
	}
	if _, err := ex.ExecContext(ctx, RebindQuery(driver, `
		INSERT INTO workspaces (id, name, kind, default_currency, ai_categories, ai_questions, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`), ws.ID, ws.Name, ws.Kind, ws.DefaultCurrency, ws.AICategories, ws.AIQuestions, formatTime(ws.CreatedAt)); err != nil {
		return err
	}
	if ownerUserID == "" {
		return nil
	}
	_, err := ex.ExecContext(ctx, RebindQuery(driver, `
		INSERT INTO workspace_members (workspace_id, user_id, role, created_at)
		VALUES (?, ?, 'owner', ?)
	`), ws.ID, ownerUserID, formatTime(ws.CreatedAt))
	return err
}

func (s *Store) GetWorkspace(ctx context.Context, id string) (*domain.Workspace, error) {
	var ws domain.Workspace
	var createdAt string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, name, kind, default_currency, ai_categories, ai_questions, created_at
		FROM workspaces WHERE id = ?
	`), id).Scan(&ws.ID, &ws.Name, &ws.Kind, &ws.DefaultCurrency, &ws.AICategories, &ws.AIQuestions, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	ws.CreatedAt, err = parseTime(createdAt)
	return &ws, err
}

func (s *Store) ListWorkspacesForUser(ctx context.Context, userID string) ([]domain.Workspace, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT w.id, w.name, w.kind, w.default_currency, w.ai_categories, w.ai_questions, w.created_at, m.role, m.person_id
		FROM workspaces w
		INNER JOIN workspace_members m ON m.workspace_id = w.id
		WHERE m.user_id = ?
		ORDER BY w.created_at ASC
	`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Workspace
	for rows.Next() {
		var ws domain.Workspace
		var createdAt string
		var personID sql.NullString
		if err := rows.Scan(&ws.ID, &ws.Name, &ws.Kind, &ws.DefaultCurrency, &ws.AICategories, &ws.AIQuestions, &createdAt, &ws.Role, &personID); err != nil {
			return nil, err
		}
		ws.PersonID = stringPtr(personID)
		if ws.CreatedAt, err = parseTime(createdAt); err != nil {
			return nil, err
		}
		out = append(out, ws)
	}
	return out, rows.Err()
}

func (s *Store) AddWorkspaceMember(ctx context.Context, m *domain.WorkspaceMember) error {
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now().UTC()
	}
	if m.Role == "" {
		m.Role = "viewer"
	}
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO workspace_members (workspace_id, user_id, role, person_id, created_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (workspace_id, user_id) DO UPDATE SET role = excluded.role, person_id = excluded.person_id
	`), m.WorkspaceID, m.UserID, m.Role, nullStringPtr(m.PersonID), formatTime(m.CreatedAt))
	return err
}

func (s *Store) GetWorkspaceMembership(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceMember, error) {
	var m domain.WorkspaceMember
	var createdAt string
	var personID sql.NullString
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT workspace_id, user_id, role, person_id, created_at
		FROM workspace_members
		WHERE workspace_id = ? AND user_id = ?
	`), workspaceID, userID).Scan(&m.WorkspaceID, &m.UserID, &m.Role, &personID, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	m.PersonID = stringPtr(personID)
	m.CreatedAt, err = parseTime(createdAt)
	return &m, err
}

// ---------------- Connections ----------------

func (s *Store) CreateConnection(ctx context.Context, c *domain.Connection) error {
	now := time.Now().UTC()
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	if c.Status == "" {
		c.Status = "pending"
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	}
	c.UpdatedAt = now
	c.HasConfig = c.EncryptedConfig != ""

	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO connections (
			id, workspace_id, provider, name, status,
			consent_expires_at, encrypted_config, last_sync_at, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), c.ID, c.WorkspaceID, c.Provider, c.Name, c.Status,
		formatTimePtr(c.ConsentExpiresAt), c.EncryptedConfig, formatTimePtr(c.LastSyncAt),
		formatTime(c.CreatedAt), formatTime(c.UpdatedAt))
	return err
}

func (s *Store) GetConnection(ctx context.Context, workspaceID, id string) (*domain.Connection, error) {
	row := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, workspace_id, provider, name, status,
		       consent_expires_at, encrypted_config, last_sync_at, created_at, updated_at
		FROM connections
		WHERE workspace_id = ? AND id = ?
	`), workspaceID, id)
	return scanConnection(row)
}

func (s *Store) ListConnections(ctx context.Context, workspaceID string) ([]domain.Connection, error) {
	if err := outOfScope(ctx); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, workspace_id, provider, name, status,
		       consent_expires_at, encrypted_config, last_sync_at, created_at, updated_at
		FROM connections
		WHERE workspace_id = ?
		ORDER BY created_at ASC
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanConnections(rows)
}

// ListActiveConnections returns the connections the scheduler syncs: active ones and those
// whose last sync failed, so a temporary bank failure heals without the user.
func (s *Store) ListActiveConnections(ctx context.Context) ([]domain.Connection, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, workspace_id, provider, name, status,
		       consent_expires_at, encrypted_config, last_sync_at, created_at, updated_at
		FROM connections
		WHERE status IN ('active', 'error')
		ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanConnections(rows)
}

func (s *Store) UpdateConnection(ctx context.Context, c *domain.Connection) error {
	c.UpdatedAt = time.Now().UTC()
	c.HasConfig = c.EncryptedConfig != ""
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE connections
		SET name = ?, status = ?, consent_expires_at = ?, encrypted_config = ?, last_sync_at = ?, updated_at = ?
		WHERE workspace_id = ? AND id = ?
	`), c.Name, c.Status, formatTimePtr(c.ConsentExpiresAt), c.EncryptedConfig, formatTimePtr(c.LastSyncAt),
		formatTime(c.UpdatedAt), c.WorkspaceID, c.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteConnection(ctx context.Context, workspaceID, id string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`
		DELETE FROM connections WHERE workspace_id = ? AND id = ?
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

func scanConnection(sc interface{ Scan(dest ...any) error }) (*domain.Connection, error) {
	var c domain.Connection
	var consentExp, lastSync sql.NullString
	var createdAt, updatedAt string
	err := sc.Scan(
		&c.ID, &c.WorkspaceID, &c.Provider, &c.Name, &c.Status,
		&consentExp, &c.EncryptedConfig, &lastSync, &createdAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.HasConfig = c.EncryptedConfig != ""
	if c.ConsentExpiresAt, err = parseTimePtr(consentExp); err != nil {
		return nil, err
	}
	if c.LastSyncAt, err = parseTimePtr(lastSync); err != nil {
		return nil, err
	}
	if c.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, err
	}
	c.UpdatedAt, err = parseTime(updatedAt)
	return &c, err
}

func scanConnections(rows *sql.Rows) ([]domain.Connection, error) {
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

// ---------------- Accounts ----------------

func (s *Store) UpsertAccount(ctx context.Context, a *domain.Account) error {
	now := time.Now().UTC()
	if a.ID == "" {
		a.ID = uuid.NewString()
	}
	if a.AccountType == "" {
		a.AccountType = "checking"
	}
	if a.Currency == "" {
		a.Currency = "EUR"
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = now
	}
	a.UpdatedAt = now

	var existingID, existingWorkspaceID string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, workspace_id FROM accounts WHERE connection_id = ? AND external_id = ?
	`), a.ConnectionID, a.ExternalID).Scan(&existingID, &existingWorkspaceID)
	if err == nil {
		a.ID = existingID
		// Preserve the account's current workspace if reassigned across workspaces.
		a.WorkspaceID = existingWorkspaceID
		_, err = s.db.ExecContext(ctx, s.rebind(`
			UPDATE accounts
			SET name = ?, iban_masked = ?, iban_hash = ?,
			    identity_hash = CASE WHEN ? = '' THEN identity_hash ELSE ? END,
			    account_type = CASE WHEN account_type_locked THEN account_type ELSE ? END,
			    currency = ?, balance_minor = ?, balance_updated_at = ?,
			    person_id = COALESCE(person_id, ?), updated_at = ?,
			    bank_name = CASE WHEN ? = '' THEN bank_name ELSE ? END,
			    product = CASE WHEN ? = '' THEN product ELSE ? END
			WHERE id = ? AND workspace_id = ?
		`), a.Name, a.IBANMasked, a.IBANHash,
			a.IdentityHash, a.IdentityHash,
			a.AccountType, a.Currency, a.BalanceMinor, formatTimePtr(a.BalanceUpdatedAt),
			nullStringPtr(a.PersonID), formatTime(a.UpdatedAt),
			a.BankName, a.BankName, a.Product, a.Product, a.ID, existingWorkspaceID)
		return err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	_, err = s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO accounts (
			id, workspace_id, connection_id, external_id, name,
			iban_masked, iban_hash, identity_hash, account_type, currency,
			balance_minor, balance_updated_at, person_id, created_at, updated_at,
			bank_name, product
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), a.ID, a.WorkspaceID, a.ConnectionID, a.ExternalID, a.Name,
		a.IBANMasked, a.IBANHash, a.IdentityHash, a.AccountType, a.Currency,
		a.BalanceMinor, formatTimePtr(a.BalanceUpdatedAt), nullStringPtr(a.PersonID),
		formatTime(a.CreatedAt), formatTime(a.UpdatedAt), a.BankName, a.Product)
	return err
}

// AdoptAccountByIdentity mirrors AdoptAccountByIBAN for non-IBAN providers (such as PayPal
// via Enable Banking) whose session account UID can rotate on consent renewal.
func (s *Store) AdoptAccountByIdentity(ctx context.Context, connectionID, externalID, identityHash, currency string, current map[string]bool) error {
	if strings.TrimSpace(identityHash) == "" {
		return nil
	}
	var n int
	if err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT COUNT(*) FROM accounts WHERE connection_id = ? AND external_id = ?
	`), connectionID, externalID).Scan(&n); err != nil || n > 0 {
		return err
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, external_id FROM accounts
		WHERE connection_id = ? AND identity_hash = ? AND UPPER(currency) = UPPER(?)
		ORDER BY created_at ASC
	`), connectionID, identityHash, currency)
	if err != nil {
		return err
	}
	var adopt string
	for rows.Next() {
		var id, ext string
		if err := rows.Scan(&id, &ext); err != nil {
			_ = rows.Close()
			return err
		}
		if adopt == "" && !current[ext] {
			adopt = id
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	if adopt == "" {
		return nil
	}
	_, err = s.db.ExecContext(ctx, s.rebind(`UPDATE accounts SET external_id = ? WHERE id = ?`), externalID, adopt)
	return err
}

// AdoptAccountByIBAN handles banks that hand out new account IDs with every consent: when
// the connection has no account with externalID yet but one with the same IBAN and
// currency whose ID the current sync no longer reports (current), that account takes the
// new ID, so the following upsert updates it instead of creating a twin.
func (s *Store) AdoptAccountByIBAN(ctx context.Context, connectionID, externalID, ibanHash, currency string, current map[string]bool) error {
	if strings.TrimSpace(ibanHash) == "" {
		return nil
	}
	var n int
	if err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT COUNT(*) FROM accounts WHERE connection_id = ? AND external_id = ?
	`), connectionID, externalID).Scan(&n); err != nil || n > 0 {
		return err
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, external_id FROM accounts
		WHERE connection_id = ? AND iban_hash = ? AND UPPER(currency) = UPPER(?)
		ORDER BY created_at ASC
	`), connectionID, ibanHash, currency)
	if err != nil {
		return err
	}
	var adopt string
	for rows.Next() {
		var id, ext string
		if err := rows.Scan(&id, &ext); err != nil {
			_ = rows.Close()
			return err
		}
		if adopt == "" && !current[ext] {
			adopt = id
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	if adopt == "" {
		return nil
	}
	_, err = s.db.ExecContext(ctx, s.rebind(`UPDATE accounts SET external_id = ? WHERE id = ?`), externalID, adopt)
	return err
}

// AdoptAccountExternalID renames a connection's existing fallback external_id (such as
// "openbankpay:amazon-visa") to a newly discovered specific external_id (such as
// "openbankpay:card:4242") if the target external_id does not exist yet.
func (s *Store) AdoptAccountExternalID(ctx context.Context, connectionID, oldExternalID, newExternalID string) error {
	if oldExternalID == "" || newExternalID == "" || oldExternalID == newExternalID {
		return nil
	}
	var exists int
	if err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT COUNT(*) FROM accounts WHERE connection_id = ? AND external_id = ?
	`), connectionID, newExternalID).Scan(&exists); err != nil || exists > 0 {
		return err
	}
	_, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE accounts SET external_id = ?, updated_at = ?
		WHERE connection_id = ? AND external_id = ?
	`), newExternalID, formatTime(time.Now().UTC()), connectionID, oldExternalID)
	return err
}

func (s *Store) GetAccount(ctx context.Context, workspaceID, id string) (*domain.Account, error) {
	cond, ids := scopeCondition(ctx, "COALESCE(linked_account_id, id)")
	if cond != "" {
		cond = " AND " + cond
	}
	row := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, workspace_id, connection_id, external_id, name,
		       iban_masked, iban_hash, identity_hash, account_type, currency,
		       balance_minor, balance_updated_at, person_id, created_at, updated_at,
		       bank_name, product, nickname, hidden, sort_order, group_name,
		       linked_account_id, link_locked
		FROM accounts
		WHERE workspace_id = ? AND id = ?`+cond), append([]any{workspaceID, id}, ids...)...)
	return scanAccount(row)
}

func (s *Store) ListAccounts(ctx context.Context, workspaceID string) ([]domain.Account, error) {
	return s.ListAccountsFiltered(ctx, workspaceID, "")
}

// ListWorkspaceIDsForConnection returns distinct workspace IDs owning accounts linked to connectionID.
func (s *Store) ListWorkspaceIDsForConnection(ctx context.Context, connectionID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT DISTINCT workspace_id FROM accounts WHERE connection_id = ?
	`), connectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var wsID string
		if err := rows.Scan(&wsID); err != nil {
			return nil, err
		}
		out = append(out, wsID)
	}
	return out, rows.Err()
}

func scanAccount(sc interface{ Scan(dest ...any) error }) (*domain.Account, error) {
	var a domain.Account
	var balUpdated, personID, linkedID sql.NullString
	var createdAt, updatedAt string
	err := sc.Scan(
		&a.ID, &a.WorkspaceID, &a.ConnectionID, &a.ExternalID, &a.Name,
		&a.IBANMasked, &a.IBANHash, &a.IdentityHash, &a.AccountType, &a.Currency,
		&a.BalanceMinor, &balUpdated, &personID, &createdAt, &updatedAt,
		&a.BankName, &a.Product, &a.Nickname, &a.Hidden, &a.SortOrder, &a.GroupName,
		&linkedID, &a.LinkLocked,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	a.PersonID = stringPtr(personID)
	a.LinkedAccountID = stringPtr(linkedID)
	a.Brand = banks.CardBrand(a.AccountType, a.BankName, a.Product, a.Name)
	if a.BalanceUpdatedAt, err = parseTimePtr(balUpdated); err != nil {
		return nil, err
	}
	if a.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, err
	}
	a.UpdatedAt, err = parseTime(updatedAt)
	return &a, err
}

// ---------------- Transactions ----------------

// UpsertTransaction inserts or updates a transaction keyed by (account_id, dedup_hash).
// Returns created=true if newly inserted, created=false if an existing row was updated.
func (s *Store) UpsertTransaction(ctx context.Context, txItem *domain.Transaction) (created bool, err error) {
	now := time.Now().UTC()
	if txItem.ID == "" {
		txItem.ID = uuid.NewString()
	}
	if txItem.Status == "" {
		txItem.Status = "booked"
	}
	if txItem.Currency == "" {
		txItem.Currency = "EUR"
	}
	if txItem.CreatedAt.IsZero() {
		txItem.CreatedAt = now
	}
	txItem.UpdatedAt = now
	categorySource := ""
	if txItem.CategoryID != nil && *txItem.CategoryID != "" {
		categorySource = CategoryFromImport
	}

	var existingID string
	err = s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id FROM transactions WHERE account_id = ? AND dedup_hash = ?
	`), txItem.AccountID, txItem.DedupHash).Scan(&existingID)
	if err == nil {
		txItem.ID = existingID
		_, err = s.db.ExecContext(ctx, s.rebind(`
			UPDATE transactions
			SET external_id = ?, booking_date = ?, value_date = ?, amount_minor = ?,
			    currency = ?, counterparty_name = ?, counterparty_iban_masked = ?,
			    remittance_info = ?, status = ?,
			    category_source = CASE WHEN category_id IS NULL AND category_source <> 'user' THEN ? ELSE category_source END,
			    category_id = CASE WHEN category_id IS NULL AND category_source <> 'user' THEN ? ELSE category_id END,
			    contract_id = COALESCE(contract_id, ?),
			    person_id = COALESCE(person_id, ?),
			    is_internal_transfer = CASE WHEN is_internal_transfer THEN is_internal_transfer ELSE ? END,
			    raw_payload_encrypted = CASE WHEN ? <> '' THEN ? ELSE raw_payload_encrypted END,
			    updated_at = ?
			WHERE id = ? AND workspace_id = ?
		`), txItem.ExternalID, formatTime(txItem.BookingDate), formatTimePtr(txItem.ValueDate),
			txItem.AmountMinor, txItem.Currency, txItem.CounterpartyName, txItem.CounterpartyIBANMasked,
			txItem.RemittanceInfo, txItem.Status,
			categorySource, nullStringPtr(txItem.CategoryID), nullStringPtr(txItem.ContractID), nullStringPtr(txItem.PersonID),
			txItem.IsInternalTransfer, txItem.RawPayloadEncrypted, txItem.RawPayloadEncrypted,
			formatTime(txItem.UpdatedAt), txItem.ID, txItem.WorkspaceID)
		return false, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}

	_, err = s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO transactions (
			id, workspace_id, account_id, external_id, dedup_hash,
			booking_date, value_date, amount_minor, currency,
			counterparty_name, counterparty_iban_masked, remittance_info,
			status, category_id, contract_id, person_id, is_internal_transfer,
			raw_payload_encrypted, created_at, updated_at, batch_id, note, category_source
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), txItem.ID, txItem.WorkspaceID, txItem.AccountID, txItem.ExternalID, txItem.DedupHash,
		formatTime(txItem.BookingDate), formatTimePtr(txItem.ValueDate), txItem.AmountMinor, txItem.Currency,
		txItem.CounterpartyName, txItem.CounterpartyIBANMasked, txItem.RemittanceInfo,
		txItem.Status, nullStringPtr(txItem.CategoryID), nullStringPtr(txItem.ContractID), nullStringPtr(txItem.PersonID),
		txItem.IsInternalTransfer, txItem.RawPayloadEncrypted,
		formatTime(txItem.CreatedAt), formatTime(txItem.UpdatedAt), txItem.BatchID, txItem.Note, categorySource)
	return true, err
}

func (s *Store) GetTransaction(ctx context.Context, workspaceID, id string) (*domain.Transaction, error) {
	cond, ids := scopeCondition(ctx, txAccountExpr)
	if cond != "" {
		cond = " AND " + cond
	}
	row := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT t.id, t.workspace_id, t.account_id, t.external_id, t.dedup_hash,
		       t.booking_date, t.value_date, t.amount_minor, t.currency,
		       t.counterparty_name, t.counterparty_iban_masked, t.remittance_info,
		       t.status, t.category_id, t.contract_id, t.person_id, t.is_internal_transfer,
		       t.raw_payload_encrypted, t.created_at, t.updated_at,
		       COALESCE(a.linked_account_id, t.account_id), t.batch_id, t.duplicate_of, t.duplicate_state, t.note
		FROM transactions t
		LEFT JOIN accounts a ON a.id = t.account_id
		WHERE t.workspace_id = ? AND t.id = ?`+cond), append([]any{workspaceID, id}, ids...)...)
	return scanTransaction(row)
}

func buildTransactionWhere(ctx context.Context, f domain.TransactionFilter) (string, []any) {
	var where []string
	var args []any

	where = append(where, "t.workspace_id = ?")
	args = append(args, f.WorkspaceID)
	if cond, ids := scopeCondition(ctx, txAccountExpr); cond != "" {
		where = append(where, cond)
		args = append(args, ids...)
	}

	if f.AccountID != "" {
		if f.ExactAccount {
			where = append(where, "t.account_id = ?")
			args = append(args, f.AccountID)
		} else {
			where = append(where, "(t.account_id = ? OR a.linked_account_id = ?)")
			args = append(args, f.AccountID, f.AccountID)
		}
	}
	switch {
	case f.OnlyDuplicates:
		where = append(where, "t.duplicate_of IS NOT NULL")
	case !f.IncludeDuplicates:
		// Hidden duplicates stay out; open suspects stay visible until the user decides.
		where = append(where, "(t.duplicate_of IS NULL OR t.duplicate_state = 'suspect')")
	}
	switch f.Flow {
	case "income":
		where = append(where, "t.amount_minor > 0")
	case "expenses":
		where = append(where, "t.amount_minor < 0")
	}
	if f.CategoryID != "" {
		if f.CategoryID == "uncategorized" {
			where = append(where, "t.category_id IS NULL")
		} else {
			where = append(where, "t.category_id = ?")
			args = append(args, f.CategoryID)
		}
	}
	if f.ContractID != "" {
		where = append(where, "t.contract_id = ?")
		args = append(args, f.ContractID)
	}
	if f.PersonID != "" {
		where = append(where, "COALESCE(t.person_id, pa.person_id, a.person_id) = ?")
		args = append(args, f.PersonID)
	}
	if f.FromDate != nil {
		where = append(where, "t.booking_date >= ?")
		args = append(args, formatTime(*f.FromDate))
	}
	if f.ToDate != nil {
		where = append(where, "t.booking_date <= ?")
		args = append(args, formatTime(*f.ToDate))
	}
	if f.Status != "" {
		where = append(where, "t.status = ?")
		args = append(args, f.Status)
	}
	if f.ExcludeInternalTransfer {
		where = append(where, "t.is_internal_transfer = FALSE")
	}
	if q := strings.TrimSpace(f.Search); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		where = append(where, "(LOWER(t.counterparty_name) LIKE ? OR LOWER(t.remittance_info) LIKE ?)")
		args = append(args, like, like)
	}

	return strings.Join(where, " AND "), args
}

func (s *Store) CountTransactions(ctx context.Context, f domain.TransactionFilter) (int, error) {
	whereClause, args := buildTransactionWhere(ctx, f)
	query := fmt.Sprintf(`
		SELECT COUNT(*)
		FROM transactions t
		LEFT JOIN accounts a ON a.id = t.account_id
		LEFT JOIN accounts pa ON pa.id = a.linked_account_id
		WHERE %s
	`, whereClause)
	var total int
	err := s.db.QueryRowContext(ctx, s.rebind(query), args...).Scan(&total)
	return total, err
}

func (s *Store) ListTransactions(ctx context.Context, f domain.TransactionFilter) ([]domain.Transaction, error) {
	whereClause, args := buildTransactionWhere(ctx, f)

	var query string
	if f.Unlimited {
		query = fmt.Sprintf(`
			SELECT t.id, t.workspace_id, t.account_id, t.external_id, t.dedup_hash,
			       t.booking_date, t.value_date, t.amount_minor, t.currency,
			       t.counterparty_name, t.counterparty_iban_masked, t.remittance_info,
			       t.status, t.category_id, t.contract_id, t.person_id, t.is_internal_transfer,
			       t.raw_payload_encrypted, t.created_at, t.updated_at,
			       COALESCE(a.linked_account_id, t.account_id), t.batch_id, t.duplicate_of, t.duplicate_state, t.note
			FROM transactions t
			LEFT JOIN accounts a ON a.id = t.account_id
			LEFT JOIN accounts pa ON pa.id = a.linked_account_id
			WHERE %s
			ORDER BY t.booking_date DESC, t.created_at DESC, t.id DESC
		`, whereClause)
	} else {
		limit := f.Limit
		if limit <= 0 || limit > 1000 {
			limit = 200
		}
		offset := f.Offset
		if offset < 0 {
			offset = 0
		}
		query = fmt.Sprintf(`
			SELECT t.id, t.workspace_id, t.account_id, t.external_id, t.dedup_hash,
			       t.booking_date, t.value_date, t.amount_minor, t.currency,
			       t.counterparty_name, t.counterparty_iban_masked, t.remittance_info,
			       t.status, t.category_id, t.contract_id, t.person_id, t.is_internal_transfer,
			       t.raw_payload_encrypted, t.created_at, t.updated_at,
			       COALESCE(a.linked_account_id, t.account_id), t.batch_id, t.duplicate_of, t.duplicate_state, t.note
			FROM transactions t
			LEFT JOIN accounts a ON a.id = t.account_id
			LEFT JOIN accounts pa ON pa.id = a.linked_account_id
			WHERE %s
			ORDER BY t.booking_date DESC, t.created_at DESC, t.id DESC
			LIMIT ? OFFSET ?
		`, whereClause)
		args = append(args, limit, offset)
	}

	rows, err := s.db.QueryContext(ctx, s.rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Transaction
	for rows.Next() {
		txItem, err := scanTransaction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *txItem)
	}
	return out, rows.Err()
}

func (s *Store) UpdateTransactionClassification(
	ctx context.Context,
	workspaceID, txID string,
	categoryID, contractID *string,
	counterpartyName *string,
	isInternalTransfer *bool,
) error {
	return s.UpdateTransactionPatch(ctx, workspaceID, txID, TransactionPatch{
		CategoryID:         categoryID,
		ContractID:         contractID,
		CounterpartyName:   counterpartyName,
		IsInternalTransfer: isInternalTransfer,
	})
}

func scanTransaction(sc interface{ Scan(dest ...any) error }) (*domain.Transaction, error) {
	var t domain.Transaction
	var bookingDate, createdAt, updatedAt string
	var valueDate, categoryID, contractID, personID, duplicateOf sql.NullString
	err := sc.Scan(
		&t.ID, &t.WorkspaceID, &t.SourceAccountID, &t.ExternalID, &t.DedupHash,
		&bookingDate, &valueDate, &t.AmountMinor, &t.Currency,
		&t.CounterpartyName, &t.CounterpartyIBANMasked, &t.RemittanceInfo,
		&t.Status, &categoryID, &contractID, &personID, &t.IsInternalTransfer,
		&t.RawPayloadEncrypted, &createdAt, &updatedAt,
		&t.AccountID, &t.BatchID, &duplicateOf, &t.DuplicateState, &t.Note,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if t.BookingDate, err = parseTime(bookingDate); err != nil {
		return nil, err
	}
	if t.ValueDate, err = parseTimePtr(valueDate); err != nil {
		return nil, err
	}
	t.CategoryID = stringPtr(categoryID)
	t.ContractID = stringPtr(contractID)
	t.PersonID = stringPtr(personID)
	t.DuplicateOf = stringPtr(duplicateOf)
	t.MerchantLogo, t.MerchantName = merchants.LogoURL(t.CounterpartyName), merchants.DisplayName(t.CounterpartyName)
	if t.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, err
	}
	t.UpdatedAt, err = parseTime(updatedAt)
	return &t, err
}

// ---------------- Categories ----------------

func (s *Store) CreateCategory(ctx context.Context, c *domain.Category) error {
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO categories (id, workspace_id, parent_id, name, icon, color, is_system, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`), c.ID, c.WorkspaceID, nullStringPtr(c.ParentID), c.Name, c.Icon, c.Color, c.IsSystem, formatTime(c.CreatedAt))
	return err
}

// CategoryInWorkspace reports whether a category exists in the workspace.
func (s *Store) CategoryInWorkspace(ctx context.Context, workspaceID, id string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT COUNT(*) FROM categories WHERE workspace_id = ? AND id = ?`), workspaceID, id).Scan(&n)
	return n > 0, err
}

// PrimaryAccountOfTransaction returns the account a booking shows under, within the scope of ctx.
func (s *Store) PrimaryAccountOfTransaction(ctx context.Context, workspaceID, id string) (string, error) {
	cond, ids := scopeCondition(ctx, txAccountExpr)
	if cond != "" {
		cond = " AND " + cond
	}
	var acct string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT `+txAccountExpr+` FROM transactions t JOIN accounts a ON a.id = t.account_id
		WHERE t.workspace_id = ? AND t.id = ?`+cond), append([]any{workspaceID, id}, ids...)...).Scan(&acct)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return acct, err
}

func (s *Store) ListCategories(ctx context.Context, workspaceID string) ([]domain.Category, error) {
	// A read-only account share only learns the categories its bookings and contracts use
	// (with their parents); an editing one picks from all of the owner's categories.
	cond, args := "", []any(nil)
	if sc := AccountScopeFrom(ctx); sc != nil && len(sc.Edit) == 0 {
		used, a1 := scopedUse(ctx, "id", "category_id")
		contracts, a2 := scopedUse(ctx, "id", "contract_id")
		used += " OR id IN (SELECT category_id FROM contracts WHERE category_id IS NOT NULL AND " + contracts + ")"
		cond = " AND (" + used + " OR id IN (SELECT parent_id FROM categories WHERE parent_id IS NOT NULL AND (" + used + ")))"
		once := append(append([]any{}, a1...), a2...)
		args = append(append(args, once...), once...)
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, workspace_id, parent_id, name, icon, color, is_system, created_at
		FROM categories
		WHERE workspace_id = ?`+cond+`
		ORDER BY name ASC
	`), append([]any{workspaceID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Category
	for rows.Next() {
		var c domain.Category
		var parentID sql.NullString
		var createdAt string
		if err := rows.Scan(&c.ID, &c.WorkspaceID, &parentID, &c.Name, &c.Icon, &c.Color, &c.IsSystem, &createdAt); err != nil {
			return nil, err
		}
		c.ParentID = stringPtr(parentID)
		if c.CreatedAt, err = parseTime(createdAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) GetCategoryByName(ctx context.Context, workspaceID, name string) (*domain.Category, error) {
	var c domain.Category
	var parentID sql.NullString
	var createdAt string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, workspace_id, parent_id, name, icon, color, is_system, created_at
		FROM categories
		WHERE workspace_id = ? AND LOWER(name) = LOWER(?)
	`), workspaceID, name).Scan(&c.ID, &c.WorkspaceID, &parentID, &c.Name, &c.Icon, &c.Color, &c.IsSystem, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.ParentID = stringPtr(parentID)
	c.CreatedAt, err = parseTime(createdAt)
	return &c, err
}

func (s *Store) SeedDefaultCategories(ctx context.Context, workspaceID string) error {
	defaults := []struct {
		name  string
		icon  string
		color string
	}{
		{"Income", "banknote", "#16a34a"},
		{"Housing", "home", "#2563eb"},
		{"Utilities", "zap", "#eab308"},
		{"Groceries", "shopping-cart", "#22c55e"},
		{"Dining", "utensils", "#f97316"},
		{"Transport", "car", "#06b6d4"},
		{"Subscriptions", "repeat", "#8b5cf6"},
		{"Insurance", "shield", "#64748b"},
		{"Telecom", "wifi", "#0ea5e9"},
		{"Health", "heart", "#ef4444"},
		{"Shopping", "bag", "#ec4899"},
		{"Taxes & Fees", "landmark", "#78716c"},
		{"Transfer", "arrow-left-right", "#94a3b8"},
	}
	for _, d := range defaults {
		if _, err := s.GetCategoryByName(ctx, workspaceID, d.name); err == nil {
			continue
		}
		_ = s.CreateCategory(ctx, &domain.Category{
			WorkspaceID: workspaceID,
			Name:        d.name,
			Icon:        d.icon,
			Color:       d.color,
			IsSystem:    true,
		})
	}
	return nil
}

// ---------------- Rules ----------------

func (s *Store) CreateRule(ctx context.Context, r *domain.Rule) error {
	now := time.Now().UTC()
	if r.ID == "" {
		r.ID = uuid.NewString()
	}
	if len(r.MatchConditions) == 0 {
		r.MatchConditions = json.RawMessage(`{}`)
	}
	if len(r.Actions) == 0 {
		r.Actions = json.RawMessage(`{}`)
	}
	if r.CreatedAt.IsZero() {
		r.CreatedAt = now
	}
	r.UpdatedAt = now

	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO rules (id, workspace_id, name, priority, enabled, match_conditions, actions, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), r.ID, r.WorkspaceID, r.Name, r.Priority, r.Enabled, string(r.MatchConditions), string(r.Actions),
		formatTime(r.CreatedAt), formatTime(r.UpdatedAt))
	return err
}

func (s *Store) ListRules(ctx context.Context, workspaceID string) ([]domain.Rule, error) {
	if err := outOfScope(ctx); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, workspace_id, name, priority, enabled, match_conditions, actions, created_at, updated_at
		FROM rules
		WHERE workspace_id = ?
		ORDER BY priority ASC, created_at ASC
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Rule
	for rows.Next() {
		var r domain.Rule
		var condStr, actStr, createdAt, updatedAt string
		if err := rows.Scan(&r.ID, &r.WorkspaceID, &r.Name, &r.Priority, &r.Enabled, &condStr, &actStr, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		r.MatchConditions = json.RawMessage(condStr)
		r.Actions = json.RawMessage(actStr)
		if r.CreatedAt, err = parseTime(createdAt); err != nil {
			return nil, err
		}
		if r.UpdatedAt, err = parseTime(updatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpdateRule(ctx context.Context, r *domain.Rule) error {
	r.UpdatedAt = time.Now().UTC()
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE rules
		SET name = ?, priority = ?, enabled = ?, match_conditions = ?, actions = ?, updated_at = ?
		WHERE workspace_id = ? AND id = ?
	`), r.Name, r.Priority, r.Enabled, string(r.MatchConditions), string(r.Actions),
		formatTime(r.UpdatedAt), r.WorkspaceID, r.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteRule(ctx context.Context, workspaceID, id string) error {
	res, err := s.db.ExecContext(ctx, s.rebind("DELETE FROM rules WHERE workspace_id = ? AND id = ?"), workspaceID, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------- Contracts ----------------

func (s *Store) CreateContract(ctx context.Context, c *domain.Contract) error {
	now := time.Now().UTC()
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	if c.Currency == "" {
		c.Currency = "EUR"
	}
	if c.Interval == "" {
		c.Interval = "monthly"
	}
	if c.IntervalDays <= 0 {
		c.IntervalDays = 30
	}
	if c.DetectionSource == "" {
		c.DetectionSource = "manual"
	}
	if c.Status == "" {
		c.Status = "active"
	}
	if c.Kind != domain.ContractKindIncome {
		c.Kind = domain.ContractKindExpense
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	}
	c.UpdatedAt = now

	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO contracts (
			id, workspace_id, name, provider_name, category_id, person_id,
			amount_minor, previous_amount_minor, currency, interval, interval_days,
			next_due_date, cancellation_notice_days, renewal_date,
			confidence_score, detection_source, status, created_at, updated_at, kind
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), c.ID, c.WorkspaceID, c.Name, c.ProviderName, nullStringPtr(c.CategoryID), nullStringPtr(c.PersonID),
		c.AmountMinor, nullInt64Ptr(c.PreviousAmountMinor), c.Currency, c.Interval, c.IntervalDays,
		formatTimePtr(c.NextDueDate), c.CancellationNoticeDays, formatTimePtr(c.RenewalDate),
		c.ConfidenceScore, c.DetectionSource, c.Status, formatTime(c.CreatedAt), formatTime(c.UpdatedAt), c.Kind)
	return err
}

func (s *Store) GetContract(ctx context.Context, workspaceID, id string) (*domain.Contract, error) {
	cond, args := scopedUse(ctx, "id", "contract_id")
	if cond != "" {
		cond = " AND " + cond
	}
	row := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, workspace_id, name, provider_name, category_id, person_id,
		       amount_minor, previous_amount_minor, currency, interval, interval_days,
		       next_due_date, cancellation_notice_days, renewal_date,
		       confidence_score, detection_source, status, created_at, updated_at, kind
		FROM contracts
		WHERE workspace_id = ? AND id = ?`+cond), append([]any{workspaceID, id}, args...)...)
	return scanContract(row)
}

func (s *Store) ListContracts(ctx context.Context, workspaceID string) ([]domain.Contract, error) {
	// An account share only sees contracts that have bookings on its accounts.
	cond, args := scopedUse(ctx, "id", "contract_id")
	if cond != "" {
		cond = " AND " + cond
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, workspace_id, name, provider_name, category_id, person_id,
		       amount_minor, previous_amount_minor, currency, interval, interval_days,
		       next_due_date, cancellation_notice_days, renewal_date,
		       confidence_score, detection_source, status, created_at, updated_at, kind
		FROM contracts
		WHERE workspace_id = ?`+cond+`
		ORDER BY status ASC, name ASC
	`), append([]any{workspaceID}, args...)...)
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

func (s *Store) UpdateContract(ctx context.Context, c *domain.Contract) error {
	c.UpdatedAt = time.Now().UTC()
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE contracts
		SET name = ?, provider_name = ?, category_id = ?, person_id = ?, amount_minor = ?,
		    previous_amount_minor = ?, currency = ?, interval = ?, interval_days = ?,
		    next_due_date = ?, cancellation_notice_days = ?, renewal_date = ?,
		    confidence_score = ?, detection_source = ?, status = ?, updated_at = ?, kind = ?
		WHERE workspace_id = ? AND id = ?
	`), c.Name, c.ProviderName, nullStringPtr(c.CategoryID), nullStringPtr(c.PersonID), c.AmountMinor,
		nullInt64Ptr(c.PreviousAmountMinor), c.Currency, c.Interval, c.IntervalDays,
		formatTimePtr(c.NextDueDate), c.CancellationNoticeDays, formatTimePtr(c.RenewalDate),
		c.ConfidenceScore, c.DetectionSource, c.Status, formatTime(c.UpdatedAt), contractKind(c.Kind),
		c.WorkspaceID, c.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteContract(ctx context.Context, workspaceID, id string) error {
	res, err := s.db.ExecContext(ctx, s.rebind("DELETE FROM contracts WHERE workspace_id = ? AND id = ?"), workspaceID, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func contractKind(k string) string {
	if k == domain.ContractKindIncome {
		return k
	}
	return domain.ContractKindExpense
}

func scanContract(sc interface{ Scan(dest ...any) error }) (*domain.Contract, error) {
	var c domain.Contract
	var catID, personID, nextDue, renewal sql.NullString
	var prevAmt sql.NullInt64
	var createdAt, updatedAt string
	err := sc.Scan(
		&c.ID, &c.WorkspaceID, &c.Name, &c.ProviderName, &catID, &personID,
		&c.AmountMinor, &prevAmt, &c.Currency, &c.Interval, &c.IntervalDays,
		&nextDue, &c.CancellationNoticeDays, &renewal,
		&c.ConfidenceScore, &c.DetectionSource, &c.Status, &createdAt, &updatedAt, &c.Kind,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.CategoryID = stringPtr(catID)
	c.PersonID = stringPtr(personID)
	c.PreviousAmountMinor = int64Ptr(prevAmt)
	if c.NextDueDate, err = parseTimePtr(nextDue); err != nil {
		return nil, err
	}
	if c.RenewalDate, err = parseTimePtr(renewal); err != nil {
		return nil, err
	}
	if c.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, err
	}
	if c.MerchantLogo = merchants.LogoURL(c.ProviderName); c.MerchantLogo == "" {
		c.MerchantLogo = merchants.LogoURL(c.Name)
	}
	c.UpdatedAt, err = parseTime(updatedAt)
	return &c, err
}

// ---------------- API Tokens ----------------

func (s *Store) CreateAPIToken(ctx context.Context, tok *domain.APIToken) error {
	if tok.ID == "" {
		tok.ID = uuid.NewString()
	}
	if tok.PIIMode == "" {
		tok.PIIMode = "strict"
	}
	if tok.CreatedAt.IsZero() {
		tok.CreatedAt = time.Now().UTC()
	}
	scopesJSON, err := json.Marshal(tok.Scopes)
	if err != nil {
		return err
	}
	wsIDs := tok.WorkspaceIDs
	if wsIDs == nil {
		wsIDs = []string{}
	}
	wsIDsJSON, err := json.Marshal(wsIDs)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO api_tokens (
			id, user_id, workspace_id, workspace_ids, all_workspaces, name, token_hash, token_prefix,
			scopes, pii_mode, expires_at, last_used_at, revoked_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), tok.ID, tok.UserID, tok.WorkspaceID, string(wsIDsJSON), tok.AllWorkspaces, tok.Name, tok.TokenHash, tok.TokenPrefix,
		string(scopesJSON), tok.PIIMode, formatTimePtr(tok.ExpiresAt),
		formatTimePtr(tok.LastUsedAt), formatTimePtr(tok.RevokedAt), formatTime(tok.CreatedAt))
	return err
}

func (s *Store) GetAPITokenByHash(ctx context.Context, tokenHash string) (*domain.APIToken, error) {
	row := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, user_id, workspace_id, workspace_ids, all_workspaces, name, token_hash, token_prefix,
		       scopes, pii_mode, expires_at, last_used_at, revoked_at, created_at
		FROM api_tokens
		WHERE token_hash = ?
	`), tokenHash)
	return scanAPIToken(row)
}

func (s *Store) ListAPITokens(ctx context.Context, workspaceID string) ([]domain.APIToken, error) {
	if err := outOfScope(ctx); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, user_id, workspace_id, workspace_ids, all_workspaces, name, token_hash, token_prefix,
		       scopes, pii_mode, expires_at, last_used_at, revoked_at, created_at
		FROM api_tokens
		WHERE workspace_id = ?
		ORDER BY created_at DESC
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.APIToken
	for rows.Next() {
		tok, err := scanAPIToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *tok)
	}
	return out, rows.Err()
}

func (s *Store) TouchAPIToken(ctx context.Context, id string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE api_tokens SET last_used_at = ? WHERE id = ?
	`), formatTime(at), id)
	return err
}

func (s *Store) RevokeAPIToken(ctx context.Context, workspaceID, id string) error {
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE api_tokens SET revoked_at = ? WHERE workspace_id = ? AND id = ? AND revoked_at IS NULL
	`), formatTime(now), workspaceID, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func scanAPIToken(sc interface{ Scan(dest ...any) error }) (*domain.APIToken, error) {
	var t domain.APIToken
	var wsIDsJSON, scopesJSON, createdAt string
	var expiresAt, lastUsedAt, revokedAt sql.NullString
	err := sc.Scan(
		&t.ID, &t.UserID, &t.WorkspaceID, &wsIDsJSON, &t.AllWorkspaces, &t.Name, &t.TokenHash, &t.TokenPrefix,
		&scopesJSON, &t.PIIMode, &expiresAt, &lastUsedAt, &revokedAt, &createdAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(wsIDsJSON) != "" {
		if err := json.Unmarshal([]byte(wsIDsJSON), &t.WorkspaceIDs); err != nil {
			return nil, fmt.Errorf("decode token workspace_ids: %w", err)
		}
	}
	if err := json.Unmarshal([]byte(scopesJSON), &t.Scopes); err != nil {
		return nil, fmt.Errorf("decode token scopes: %w", err)
	}
	if t.ExpiresAt, err = parseTimePtr(expiresAt); err != nil {
		return nil, err
	}
	if t.LastUsedAt, err = parseTimePtr(lastUsedAt); err != nil {
		return nil, err
	}
	if t.RevokedAt, err = parseTimePtr(revokedAt); err != nil {
		return nil, err
	}
	t.CreatedAt, err = parseTime(createdAt)
	return &t, err
}

// ---------------- Sync Runs ----------------

func (s *Store) CreateSyncRun(ctx context.Context, run *domain.SyncRun) error {
	if run.ID == "" {
		run.ID = uuid.NewString()
	}
	if run.StartedAt.IsZero() {
		run.StartedAt = time.Now().UTC()
	}
	if run.Status == "" {
		run.Status = "running"
	}
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO sync_runs (
			id, connection_id, started_at, finished_at, status,
			transactions_added, transactions_updated, error_message
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`), run.ID, run.ConnectionID, formatTime(run.StartedAt), formatTimePtr(run.FinishedAt),
		run.Status, run.TransactionsAdded, run.TransactionsUpdated, run.ErrorMessage)
	return err
}

func (s *Store) FinishSyncRun(ctx context.Context, run *domain.SyncRun) error {
	if run.FinishedAt == nil {
		now := time.Now().UTC()
		run.FinishedAt = &now
	}
	_, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE sync_runs
		SET finished_at = ?, status = ?, transactions_added = ?, transactions_updated = ?, error_message = ?
		WHERE id = ?
	`), formatTimePtr(run.FinishedAt), run.Status, run.TransactionsAdded, run.TransactionsUpdated, run.ErrorMessage, run.ID)
	return err
}

func (s *Store) ListSyncRuns(ctx context.Context, connectionID string, limit int) ([]domain.SyncRun, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, connection_id, started_at, finished_at, status,
		       transactions_added, transactions_updated, error_message
		FROM sync_runs
		WHERE connection_id = ?
		ORDER BY started_at DESC
		LIMIT ?
	`), connectionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.SyncRun
	for rows.Next() {
		var r domain.SyncRun
		var startedAt string
		var finishedAt sql.NullString
		if err := rows.Scan(
			&r.ID, &r.ConnectionID, &startedAt, &finishedAt, &r.Status,
			&r.TransactionsAdded, &r.TransactionsUpdated, &r.ErrorMessage,
		); err != nil {
			return nil, err
		}
		if r.StartedAt, err = parseTime(startedAt); err != nil {
			return nil, err
		}
		if r.FinishedAt, err = parseTimePtr(finishedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---------------- OAuth States ----------------

func (s *Store) CreateOAuthState(ctx context.Context, st *domain.OAuthState) error {
	if strings.TrimSpace(st.State) == "" {
		return errors.New("oauth state is required")
	}
	if strings.TrimSpace(st.WorkspaceID) == "" || strings.TrimSpace(st.ConnectionID) == "" {
		return errors.New("oauth state workspace_id and connection_id are required")
	}
	if st.CreatedAt.IsZero() {
		st.CreatedAt = time.Now().UTC()
	}
	if st.ExpiresAt.IsZero() {
		st.ExpiresAt = st.CreatedAt.Add(15 * time.Minute)
	}
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO oauth_states (state, workspace_id, connection_id, device_id, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`), st.State, st.WorkspaceID, st.ConnectionID, nullStringPtr(st.DeviceID), formatTime(st.ExpiresAt), formatTime(st.CreatedAt))
	return err
}

func (s *Store) GetOAuthState(ctx context.Context, state string) (*domain.OAuthState, error) {
	if strings.TrimSpace(state) == "" {
		return nil, ErrNotFound
	}
	var rec domain.OAuthState
	var deviceID sql.NullString
	var expiresAt, createdAt string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT state, workspace_id, connection_id, device_id, expires_at, created_at
		FROM oauth_states
		WHERE state = ?
	`), state).Scan(&rec.State, &rec.WorkspaceID, &rec.ConnectionID, &deviceID, &expiresAt, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rec.DeviceID = stringPtr(deviceID)
	if rec.ExpiresAt, err = parseTime(expiresAt); err != nil {
		return nil, err
	}
	rec.CreatedAt, err = parseTime(createdAt)
	return &rec, err
}

// ConsumeOAuthState atomically validates and deletes a single-use OAuth state record.
// Returns ErrNotFound if the state does not exist (or was already consumed), and
// ErrOAuthStateExpired if the state has passed its expiration timestamp.
func (s *Store) ConsumeOAuthState(ctx context.Context, state string, now time.Time) (*domain.OAuthState, error) {
	if strings.TrimSpace(state) == "" {
		return nil, ErrNotFound
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}

	var rec domain.OAuthState
	var deviceID sql.NullString
	var expiresAt, createdAt string
	err = tx.QueryRowContext(ctx, s.rebind(`
		SELECT state, workspace_id, connection_id, device_id, expires_at, created_at
		FROM oauth_states
		WHERE state = ?
	`), state).Scan(&rec.State, &rec.WorkspaceID, &rec.ConnectionID, &deviceID, &expiresAt, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		_ = tx.Rollback()
		return nil, ErrNotFound
	}
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	rec.DeviceID = stringPtr(deviceID)

	res, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM oauth_states WHERE state = ?`), state)
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		_ = tx.Rollback()
		return nil, ErrNotFound
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	if rec.ExpiresAt, err = parseTime(expiresAt); err != nil {
		return nil, err
	}
	if rec.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, err
	}
	if now.UTC().After(rec.ExpiresAt) {
		return nil, ErrOAuthStateExpired
	}
	return &rec, nil
}

func (s *Store) DeleteExpiredOAuthStates(ctx context.Context, now time.Time) error {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM oauth_states WHERE expires_at <= ?`), formatTime(now))
	return err
}
