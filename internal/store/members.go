package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/zLdR89/omerta/internal/domain"
)

// Members, invites, account shares and user administration (Plan 17, ADR-0012).

var (
	// ErrInviteInvalid covers unknown, used, revoked and expired invites alike.
	ErrInviteInvalid = errors.New("invite is invalid, expired or already used")
	// ErrAlreadyMember is returned when an invite would add nothing for this user.
	ErrAlreadyMember = errors.New("you already have access to this workspace")
	// ErrInviteNewAccount is returned when an existing user redeems a server invite.
	ErrInviteNewAccount = errors.New("this invite is for a new account")
	// ErrLastOwner protects a workspace from losing its only owner.
	ErrLastOwner = errors.New("a workspace needs at least one owner; hand over ownership first")
	// ErrPersonTaken is returned when a person is already linked to another member.
	ErrPersonTaken = errors.New("person is already linked to another member")
)

type querier interface {
	execer
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (s *Store) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// lockWorkspace serialises membership changes of one workspace, so two owners cannot demote
// each other at the same time. SQLite has a single writer anyway.
func (s *Store) lockWorkspace(ctx context.Context, tx *sql.Tx, workspaceID string) error {
	q := `SELECT id FROM workspaces WHERE id = ?`
	if s.driver == "postgres" {
		q += ` FOR UPDATE`
	}
	var id string
	err := tx.QueryRowContext(ctx, s.rebind(q), workspaceID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func queryStrings(ctx context.Context, q querier, query string, args ...any) ([]string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ---------------- Members ----------------

// ListMembers returns the members of a workspace, owners first.
func (s *Store) ListMembers(ctx context.Context, workspaceID string) ([]domain.Member, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT u.id, u.email, u.display_name, m.role, m.person_id, m.created_at
		FROM workspace_members m JOIN users u ON u.id = m.user_id
		WHERE m.workspace_id = ?
		ORDER BY CASE m.role WHEN 'owner' THEN 0 WHEN 'editor' THEN 1 ELSE 2 END, m.created_at, u.id
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Member{}
	for rows.Next() {
		var m domain.Member
		var u domain.User
		var person sql.NullString
		var joined string
		if err := rows.Scan(&m.UserID, &u.Email, &u.DisplayName, &m.Role, &person, &joined); err != nil {
			return nil, err
		}
		m.Name, m.Email, m.PersonID = u.Name(), u.Email, stringPtr(person)
		if m.JoinedAt, err = parseTime(joined); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) otherOwners(ctx context.Context, q querier, workspaceID, userID string) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, s.rebind(`
		SELECT COUNT(*) FROM workspace_members m JOIN users u ON u.id = m.user_id
		WHERE m.workspace_id = ? AND m.user_id <> ? AND m.role = 'owner' AND u.disabled_at IS NULL
	`), workspaceID, userID).Scan(&n)
	return n, err
}

// MemberPatch changes a member; nil fields stay. An empty PersonID clears the link.
type MemberPatch struct {
	Role     *string
	PersonID *string
}

// UpdateMember changes role and person link of a member.
func (s *Store) UpdateMember(ctx context.Context, workspaceID, userID string, patch MemberPatch) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.lockWorkspace(ctx, tx, workspaceID); err != nil {
			return err
		}
		var role string
		err := tx.QueryRowContext(ctx, s.rebind(`SELECT role FROM workspace_members WHERE workspace_id = ? AND user_id = ?`),
			workspaceID, userID).Scan(&role)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if patch.Role != nil && *patch.Role != role {
			if role == domain.RoleOwner {
				n, err := s.otherOwners(ctx, tx, workspaceID, userID)
				if err != nil {
					return err
				}
				if n == 0 {
					return ErrLastOwner
				}
				if err := s.revokeInvitesOf(ctx, tx, workspaceID, userID); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`),
				*patch.Role, workspaceID, userID); err != nil {
				return err
			}
		}
		if patch.PersonID != nil {
			if *patch.PersonID != "" {
				taken, err := s.personTaken(ctx, tx, workspaceID, *patch.PersonID, userID)
				if err != nil {
					return err
				}
				if taken {
					return ErrPersonTaken
				}
			}
			if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE workspace_members SET person_id = ? WHERE workspace_id = ? AND user_id = ?`),
				nullString(*patch.PersonID), workspaceID, userID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) personTaken(ctx context.Context, q querier, workspaceID, personID, exceptUserID string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, s.rebind(`
		SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ? AND person_id = ? AND user_id <> ?
	`), workspaceID, personID, exceptUserID).Scan(&n)
	return n > 0, err
}

// revokeInvitesOf ends the open invites a user made for a workspace they no longer own.
func (s *Store) revokeInvitesOf(ctx context.Context, tx *sql.Tx, workspaceID, userID string) error {
	_, err := tx.ExecContext(ctx, s.rebind(`
		UPDATE invites SET revoked_at = ? WHERE workspace_id = ? AND created_by = ? AND used_at IS NULL AND revoked_at IS NULL
	`), formatTime(time.Now().UTC()), workspaceID, userID)
	return err
}

// RemoveMember ends a membership and everything that hangs on it: the member's API tokens
// for the workspace, their alert channels bound to it and the invites they made.
func (s *Store) RemoveMember(ctx context.Context, workspaceID, userID string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.lockWorkspace(ctx, tx, workspaceID); err != nil {
			return err
		}
		var role string
		err := tx.QueryRowContext(ctx, s.rebind(`SELECT role FROM workspace_members WHERE workspace_id = ? AND user_id = ?`),
			workspaceID, userID).Scan(&role)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if role == domain.RoleOwner {
			n, err := s.otherOwners(ctx, tx, workspaceID, userID)
			if err != nil {
				return err
			}
			if n == 0 {
				return ErrLastOwner
			}
		}
		if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM workspace_members WHERE workspace_id = ? AND user_id = ?`), workspaceID, userID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM notification_channels WHERE workspace_id = ? AND user_id = ?`), workspaceID, userID); err != nil {
			return err
		}
		if err := s.revokeInvitesOf(ctx, tx, workspaceID, userID); err != nil {
			return err
		}
		return s.revokeTokensFor(ctx, tx, workspaceID, userID)
	})
}

// revokeTokensFor revokes the user's API tokens made for the workspace and takes it off the
// allowlist of their other tokens.
func (s *Store) revokeTokensFor(ctx context.Context, tx *sql.Tx, workspaceID, userID string) error {
	if _, err := tx.ExecContext(ctx, s.rebind(`
		UPDATE api_tokens SET revoked_at = ? WHERE user_id = ? AND workspace_id = ? AND revoked_at IS NULL
	`), formatTime(time.Now().UTC()), userID, workspaceID); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, s.rebind(`SELECT id, workspace_ids FROM api_tokens WHERE user_id = ?`), userID)
	if err != nil {
		return err
	}
	changed := map[string]string{}
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			_ = rows.Close()
			return err
		}
		var ids []string
		if json.Unmarshal([]byte(raw), &ids) != nil {
			continue
		}
		kept := make([]string, 0, len(ids))
		for _, w := range ids {
			if w != workspaceID {
				kept = append(kept, w)
			}
		}
		if len(kept) != len(ids) {
			b, _ := json.Marshal(kept)
			changed[id] = string(b)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	for id, v := range changed {
		if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE api_tokens SET workspace_ids = ? WHERE id = ?`), v, id); err != nil {
			return err
		}
	}
	return nil
}

// ---------------- Invites ----------------

const inviteColumns = `id, kind, secret_hash, workspace_id, role, person_id, access, user_id, created_by, created_at, expires_at, used_at, revoked_at`

func scanInvite(row rowScanner) (*domain.Invite, error) {
	var i domain.Invite
	var ws, role, person, access, user, used, revoked sql.NullString
	var created, expires string
	err := row.Scan(&i.ID, &i.Kind, &i.SecretHash, &ws, &role, &person, &access, &user, &i.CreatedBy, &created, &expires, &used, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	i.WorkspaceID, i.Role, i.PersonID, i.Access, i.UserID = stringPtr(ws), role.String, stringPtr(person), access.String, stringPtr(user)
	if i.CreatedAt, err = parseTime(created); err != nil {
		return nil, err
	}
	if i.ExpiresAt, err = parseTime(expires); err != nil {
		return nil, err
	}
	if i.UsedAt, err = parseTimePtr(used); err != nil {
		return nil, err
	}
	i.RevokedAt, err = parseTimePtr(revoked)
	return &i, err
}

// CreateInvite stores an invite. Share invites name primary accounts of the workspace;
// ErrNotFound is returned when one is not. A password reset replaces the user's open ones.
func (s *Store) CreateInvite(ctx context.Context, i *domain.Invite) error {
	if i.ID == "" {
		i.ID = uuid.NewString()
	}
	if i.CreatedAt.IsZero() {
		i.CreatedAt = time.Now().UTC()
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if i.Kind == domain.InvitePasswordReset && i.UserID != nil {
			if _, err := tx.ExecContext(ctx, s.rebind(`
				UPDATE invites SET revoked_at = ? WHERE user_id = ? AND kind = 'password_reset' AND used_at IS NULL AND revoked_at IS NULL
			`), formatTime(i.CreatedAt), *i.UserID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, s.rebind(`
			INSERT INTO invites (`+inviteColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`), i.ID, i.Kind, i.SecretHash, nullStringPtr(i.WorkspaceID), nullString(i.Role), nullStringPtr(i.PersonID),
			nullString(i.Access), nullStringPtr(i.UserID), i.CreatedBy, formatTime(i.CreatedAt), formatTime(i.ExpiresAt),
			formatTimePtr(i.UsedAt), formatTimePtr(i.RevokedAt)); err != nil {
			return err
		}
		if i.WorkspaceID == nil {
			return nil
		}
		for _, id := range i.AccountIDs {
			if err := s.requireShareable(ctx, tx, *i.WorkspaceID, id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, s.rebind(`INSERT INTO invite_accounts (invite_id, account_id) VALUES (?, ?)`), i.ID, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) requireShareable(ctx context.Context, q querier, workspaceID, accountID string) error {
	var n int
	if err := q.QueryRowContext(ctx, s.rebind(`
		SELECT COUNT(*) FROM accounts WHERE id = ? AND workspace_id = ? AND linked_account_id IS NULL
	`), accountID, workspaceID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ListOpenInvites returns the usable invites of a workspace, or the server invites when
// workspaceID is empty.
func (s *Store) ListOpenInvites(ctx context.Context, workspaceID string, now time.Time) ([]domain.Invite, error) {
	where, args := `kind = 'server'`, []any{}
	if workspaceID != "" {
		where, args = `workspace_id = ?`, []any{workspaceID}
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT `+inviteColumns+` FROM invites
		WHERE `+where+` AND used_at IS NULL AND revoked_at IS NULL
		ORDER BY created_at DESC, id
	`), args...)
	if err != nil {
		return nil, err
	}
	out := []domain.Invite{}
	for rows.Next() {
		i, err := scanInvite(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		if now.Before(i.ExpiresAt) {
			out = append(out, *i)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	for k := range out {
		if out[k].Kind == domain.InviteShare {
			if out[k].AccountIDs, err = s.inviteAccounts(ctx, s.db, &out[k]); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func (s *Store) inviteAccounts(ctx context.Context, q querier, i *domain.Invite) ([]string, error) {
	return queryStrings(ctx, q, s.rebind(`
		SELECT ia.account_id FROM invite_accounts ia JOIN accounts a ON a.id = ia.account_id
		WHERE ia.invite_id = ? AND a.workspace_id = ? AND a.linked_account_id IS NULL
		ORDER BY a.sort_order, a.created_at, a.id
	`), i.ID, *i.WorkspaceID)
}

// RevokeInvite ends an open invite of a workspace, or a server invite when workspaceID is empty.
func (s *Store) RevokeInvite(ctx context.Context, workspaceID, id string, now time.Time) error {
	q, args := `UPDATE invites SET revoked_at = ? WHERE id = ? AND used_at IS NULL AND revoked_at IS NULL AND kind = 'server'`,
		[]any{formatTime(now), id}
	if workspaceID != "" {
		q = `UPDATE invites SET revoked_at = ? WHERE id = ? AND used_at IS NULL AND revoked_at IS NULL AND workspace_id = ?`
		args = append(args, workspaceID)
	}
	res, err := s.db.ExecContext(ctx, s.rebind(q), args...)
	return requireOneRow(res, err)
}

// OpenInvite returns a usable invite by the hash of its secret, or ErrInviteInvalid. An
// invite dies with the right to make it: when its maker is disabled or no longer an owner
// (or admin), and when none of the accounts it names can be shared any more.
func (s *Store) OpenInvite(ctx context.Context, secretHash string, now time.Time) (*domain.Invite, error) {
	return s.openInvite(ctx, s.db, secretHash, now)
}

func (s *Store) openInvite(ctx context.Context, q querier, secretHash string, now time.Time) (*domain.Invite, error) {
	i, err := scanInvite(q.QueryRowContext(ctx, s.rebind(`SELECT `+inviteColumns+` FROM invites WHERE secret_hash = ?`), secretHash))
	if errors.Is(err, ErrNotFound) {
		return nil, ErrInviteInvalid
	}
	if err != nil {
		return nil, err
	}
	if i.UsedAt != nil || i.RevokedAt != nil || !now.Before(i.ExpiresAt) {
		return nil, ErrInviteInvalid
	}
	maker, err := scanUser(q.QueryRowContext(ctx, s.rebind(`SELECT `+userColumns+` FROM users WHERE id = ?`), i.CreatedBy))
	if err != nil {
		return nil, ErrInviteInvalid
	}
	if maker.DisabledAt != nil {
		return nil, ErrInviteInvalid
	}
	switch i.Kind {
	case domain.InviteWorkspace, domain.InviteShare:
		if i.WorkspaceID == nil {
			return nil, ErrInviteInvalid
		}
		var role string
		if err := q.QueryRowContext(ctx, s.rebind(`SELECT role FROM workspace_members WHERE workspace_id = ? AND user_id = ?`),
			*i.WorkspaceID, i.CreatedBy).Scan(&role); err != nil || role != domain.RoleOwner {
			return nil, ErrInviteInvalid
		}
		if i.Kind == domain.InviteShare {
			if i.AccountIDs, err = s.inviteAccounts(ctx, q, i); err != nil {
				return nil, err
			}
			if len(i.AccountIDs) == 0 {
				return nil, ErrInviteInvalid
			}
		}
	case domain.InviteServer:
		if maker.Role != "admin" {
			return nil, ErrInviteInvalid
		}
	case domain.InvitePasswordReset:
		// Made by the admin, or by the user through "forgot password".
		if i.UserID == nil || (maker.Role != "admin" && *i.UserID != maker.ID) {
			return nil, ErrInviteInvalid
		}
	default:
		return nil, ErrInviteInvalid
	}
	return i, nil
}

func (s *Store) consumeInvite(ctx context.Context, tx *sql.Tx, id, userID string, now time.Time) error {
	res, err := tx.ExecContext(ctx, s.rebind(`
		UPDATE invites SET used_at = ?, used_by = ? WHERE id = ? AND used_at IS NULL AND revoked_at IS NULL
	`), formatTime(now), userID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrInviteInvalid
	}
	return nil
}

// Redemption describes who redeems an invite: an existing user (UserID) or a new one
// (NewUser with their private NewWorkspace). Device is paired in the same step if set.
type Redemption struct {
	SecretHash   string
	Now          time.Time
	UserID       string
	NewUser      *domain.User
	NewWorkspace *domain.Workspace
	Device       *domain.Device
}

// RedeemInvite applies a workspace, share or server invite in one transaction: either the
// invite is used and the access exists, or nothing changed.
func (s *Store) RedeemInvite(ctx context.Context, r Redemption) (*domain.Invite, error) {
	var inv *domain.Invite
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		if inv, err = s.openInvite(ctx, tx, r.SecretHash, r.Now); err != nil {
			return err
		}
		if inv.Kind == domain.InvitePasswordReset {
			return ErrInviteInvalid
		}
		userID := r.UserID
		if r.NewUser != nil {
			if err := insertUser(ctx, tx, s.driver, r.NewUser); err != nil {
				return err
			}
			userID = r.NewUser.ID
			if err := insertWorkspace(ctx, tx, s.driver, r.NewWorkspace, userID); err != nil {
				return err
			}
		} else if inv.Kind == domain.InviteServer {
			return ErrInviteNewAccount
		}
		if err := s.consumeInvite(ctx, tx, inv.ID, userID, r.Now); err != nil {
			return err
		}
		if inv.WorkspaceID != nil {
			if err := s.applyInvite(ctx, tx, inv, userID, r.Now); err != nil {
				return err
			}
		}
		if r.Device != nil {
			r.Device.UserID = userID
			return insertDevice(ctx, tx, s.driver, r.Device)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return inv, nil
}

func (s *Store) applyInvite(ctx context.Context, tx *sql.Tx, inv *domain.Invite, userID string, now time.Time) error {
	ws := *inv.WorkspaceID
	if err := s.lockWorkspace(ctx, tx, ws); err != nil {
		return err
	}
	var members int
	if err := tx.QueryRowContext(ctx, s.rebind(`SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ? AND user_id = ?`),
		ws, userID).Scan(&members); err != nil {
		return err
	}
	if members > 0 {
		return ErrAlreadyMember
	}
	if inv.Kind == domain.InviteShare {
		for _, id := range inv.AccountIDs {
			// A second share never lowers what the first one allowed.
			if _, err := tx.ExecContext(ctx, s.rebind(`
				INSERT INTO account_shares (account_id, user_id, access, created_by, created_at)
				VALUES (?, ?, ?, ?, ?)
				ON CONFLICT (account_id, user_id) DO UPDATE
				SET access = CASE WHEN account_shares.access = 'edit' THEN 'edit' ELSE excluded.access END
			`), id, userID, inv.Access, inv.CreatedBy, formatTime(now)); err != nil {
				return err
			}
		}
		return nil
	}
	person := inv.PersonID
	if person != nil {
		taken, err := s.personTaken(ctx, tx, ws, *person, userID)
		if err != nil {
			return err
		}
		if taken {
			person = nil
		}
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`
		INSERT INTO workspace_members (workspace_id, user_id, role, person_id, created_at) VALUES (?, ?, ?, ?, ?)
	`), ws, userID, inv.Role, nullStringPtr(person), formatTime(now)); err != nil {
		return err
	}
	// A member sees everything, so an earlier account share has nothing left to add.
	return s.deleteShare(ctx, tx, ws, userID)
}

// RedeemPasswordReset uses a reset invite and sets the new password; every session ends.
func (s *Store) RedeemPasswordReset(ctx context.Context, secretHash, passwordHash string, now time.Time) (*domain.User, error) {
	var u *domain.User
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		inv, err := s.openInvite(ctx, tx, secretHash, now)
		if err != nil {
			return err
		}
		if inv.Kind != domain.InvitePasswordReset {
			return ErrInviteInvalid
		}
		u, err = scanUser(tx.QueryRowContext(ctx, s.rebind(`SELECT `+userColumns+` FROM users WHERE id = ?`), *inv.UserID))
		if err != nil || u.DisabledAt != nil {
			return ErrInviteInvalid
		}
		if err := s.consumeInvite(ctx, tx, inv.ID, u.ID, now); err != nil {
			return err
		}
		return s.setPassword(ctx, tx, u.ID, passwordHash, "")
	})
	if err != nil {
		return nil, err
	}
	return u, nil
}

// ---------------- Account shares ----------------

const sharesFrom = ` FROM account_shares s JOIN accounts a ON a.id = s.account_id WHERE a.linked_account_id IS NULL`

// ShareScope returns what userID may see of a workspace through account shares, or
// ErrNotFound when nothing is shared with them.
func (s *Store) ShareScope(ctx context.Context, workspaceID, userID string) (*AccountScope, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`SELECT s.account_id, s.access`+sharesFrom+` AND a.workspace_id = ? AND s.user_id = ?`), workspaceID, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	sc := &AccountScope{Edit: map[string]bool{}}
	for rows.Next() {
		var id, access string
		if err := rows.Scan(&id, &access); err != nil {
			return nil, err
		}
		sc.AccountIDs = append(sc.AccountIDs, id)
		if access == domain.AccessEdit {
			sc.Edit[id] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(sc.AccountIDs) == 0 {
		return nil, ErrNotFound
	}
	return sc, nil
}

// ListShares returns the account shares of a workspace, one per recipient.
func (s *Store) ListShares(ctx context.Context, workspaceID string) ([]domain.Share, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT s.user_id, u.email, u.display_name, s.account_id, s.access, s.created_at
		FROM account_shares s
		JOIN accounts a ON a.id = s.account_id
		JOIN users u ON u.id = s.user_id
		WHERE a.linked_account_id IS NULL AND a.workspace_id = ?
		ORDER BY s.created_at, s.user_id, a.sort_order, a.created_at, a.id
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Share{}
	at := map[string]int{}
	for rows.Next() {
		var u domain.User
		var sa domain.SharedAccount
		var created string
		if err := rows.Scan(&u.ID, &u.Email, &u.DisplayName, &sa.AccountID, &sa.Access, &created); err != nil {
			return nil, err
		}
		k, ok := at[u.ID]
		if !ok {
			k = len(out)
			at[u.ID] = k
			t, err := parseTime(created)
			if err != nil {
				return nil, err
			}
			out = append(out, domain.Share{ID: u.ID, Name: u.Name(), Email: u.Email, Access: domain.AccessView, CreatedAt: t})
		}
		if sa.Access == domain.AccessEdit {
			out[k].Access = domain.AccessEdit
		}
		out[k].Accounts = append(out[k].Accounts, sa)
	}
	return out, rows.Err()
}

// ListSharedEntries returns what others share with userID, one entry per workspace.
func (s *Store) ListSharedEntries(ctx context.Context, userID string) ([]domain.SharedEntry, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT w.id, w.default_currency, s.account_id, s.access, COALESCE(u.email, ''), COALESCE(u.display_name, '')
		FROM account_shares s
		JOIN accounts a ON a.id = s.account_id
		JOIN workspaces w ON w.id = a.workspace_id
		LEFT JOIN users u ON u.id = s.created_by
		WHERE a.linked_account_id IS NULL AND s.user_id = ?
		ORDER BY w.created_at, w.id, a.sort_order, a.created_at, a.id
	`), userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.SharedEntry{}
	for rows.Next() {
		var ws, cur, acct, access string
		var u domain.User
		if err := rows.Scan(&ws, &cur, &acct, &access, &u.Email, &u.DisplayName); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ID != ws {
			out = append(out, domain.SharedEntry{ID: ws, SharedBy: u.Name(), Access: domain.AccessView, DefaultCurrency: cur, EditAccountIDs: []string{}})
		}
		e := &out[len(out)-1]
		e.AccountIDs = append(e.AccountIDs, acct)
		if access == domain.AccessEdit {
			e.Access = domain.AccessEdit
			e.EditAccountIDs = append(e.EditAccountIDs, acct)
		}
	}
	return out, rows.Err()
}

// GrantShare gives userID access to one account directly, without an invite.
func (s *Store) GrantShare(ctx context.Context, accountID, userID, access, by string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO account_shares (account_id, user_id, access, created_by, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (account_id, user_id) DO UPDATE SET access = excluded.access
	`), accountID, userID, access, by, formatTime(at))
	return err
}

// UpdateShare replaces the access level and account list of an existing share. nil accounts
// keep the list, an empty access keeps the levels (new accounts then start as view).
func (s *Store) UpdateShare(ctx context.Context, workspaceID, userID, access string, accountIDs []string, by string) error {
	cur, err := s.ShareScope(ctx, workspaceID, userID)
	if err != nil {
		return err
	}
	if accountIDs == nil {
		accountIDs = cur.AccountIDs
	}
	had := map[string]bool{}
	for _, id := range cur.AccountIDs {
		had[id] = true
	}
	now := formatTime(time.Now().UTC())
	return s.inTx(ctx, func(tx *sql.Tx) error {
		want := map[string]bool{}
		for _, id := range accountIDs {
			if err := s.requireShareable(ctx, tx, workspaceID, id); err != nil {
				return err
			}
			want[id] = true
			level := access
			if level == "" {
				if had[id] {
					continue
				}
				level = domain.AccessView
			}
			if _, err := tx.ExecContext(ctx, s.rebind(`
				INSERT INTO account_shares (account_id, user_id, access, created_by, created_at) VALUES (?, ?, ?, ?, ?)
				ON CONFLICT (account_id, user_id) DO UPDATE SET access = excluded.access
			`), id, userID, level, by, now); err != nil {
				return err
			}
		}
		for _, id := range cur.AccountIDs {
			if !want[id] {
				if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM account_shares WHERE account_id = ? AND user_id = ?`), id, userID); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// DeleteShare ends everything the workspace shares with userID.
func (s *Store) DeleteShare(ctx context.Context, workspaceID, userID string) error {
	if _, err := s.ShareScope(ctx, workspaceID, userID); err != nil {
		return err
	}
	return s.deleteShare(ctx, s.db, workspaceID, userID)
}

func (s *Store) deleteShare(ctx context.Context, ex execer, workspaceID, userID string) error {
	_, err := ex.ExecContext(ctx, s.rebind(`
		DELETE FROM account_shares WHERE user_id = ? AND account_id IN (SELECT id FROM accounts WHERE workspace_id = ?)
	`), userID, workspaceID)
	return err
}

// endAccountShares ends the shares of one account and takes it out of open share invites
// (it moved to another workspace or was merged into a different account).
func (s *Store) endAccountShares(ctx context.Context, ex execer, accountID string) error {
	for _, table := range []string{"account_shares", "invite_accounts"} {
		// #nosec G202 -- table names are the constants above
		if _, err := ex.ExecContext(ctx, s.rebind(`DELETE FROM `+table+` WHERE account_id = ?`), accountID); err != nil {
			return err
		}
	}
	return nil
}

// moveAccountShares hands the shares of an account to the account that now stands for the
// same real account (same IBAN), e.g. after a bank connection was renewed.
func (s *Store) moveAccountShares(ctx context.Context, fromID, toID string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, s.rebind(`
			INSERT INTO account_shares (account_id, user_id, access, created_by, created_at)
			SELECT ?, user_id, access, created_by, created_at FROM account_shares WHERE account_id = ?
			ON CONFLICT (account_id, user_id) DO NOTHING
		`), toID, fromID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, s.rebind(`
			INSERT INTO invite_accounts (invite_id, account_id)
			SELECT invite_id, ? FROM invite_accounts WHERE account_id = ?
			ON CONFLICT (invite_id, account_id) DO NOTHING
		`), toID, fromID); err != nil {
			return err
		}
		return s.endAccountShares(ctx, tx, fromID)
	})
}

// ---------------- Users ----------------

// UserSummary is a user as the instance admin sees them (no financial data).
type UserSummary struct {
	domain.User
	WorkspaceCount int `json:"workspace_count"`
}

// ListUsers returns every user of this server, oldest first.
func (s *Store) ListUsers(ctx context.Context) ([]UserSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+userColumns+`, (SELECT COUNT(*) FROM workspace_members m WHERE m.user_id = users.id)
		FROM users ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []UserSummary{}
	for rows.Next() {
		var n int
		u, err := scanUser(extraScanner{rows, &n})
		if err != nil {
			return nil, err
		}
		out = append(out, UserSummary{User: *u, WorkspaceCount: n})
	}
	return out, rows.Err()
}

// extraScanner scans one more column after those the wrapped scan function knows.
type extraScanner struct {
	row   rowScanner
	extra any
}

func (e extraScanner) Scan(dest ...any) error { return e.row.Scan(append(dest, e.extra)...) }

// SetDisplayName stores how other people see the user.
func (s *Store) SetDisplayName(ctx context.Context, userID, name string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`UPDATE users SET display_name = ? WHERE id = ?`), name, userID)
	return requireOneRow(res, err)
}

// SetPassword stores a new password hash and ends every session except keepSessionHash.
func (s *Store) SetPassword(ctx context.Context, userID, passwordHash, keepSessionHash string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error { return s.setPassword(ctx, tx, userID, passwordHash, keepSessionHash) })
}

func (s *Store) setPassword(ctx context.Context, tx *sql.Tx, userID, passwordHash, keepSessionHash string) error {
	res, err := tx.ExecContext(ctx, s.rebind(`UPDATE users SET password_hash = ? WHERE id = ?`), passwordHash, userID)
	if err := requireOneRow(res, err); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`
		UPDATE invites SET revoked_at = ? WHERE user_id = ? AND kind = 'password_reset' AND used_at IS NULL AND revoked_at IS NULL
	`), formatTime(time.Now().UTC()), userID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, s.rebind(`DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`), userID, keepSessionHash)
	return err
}

// SetUserDisabled blocks or re-enables a user. Disabling ends every session at once.
func (s *Store) SetUserDisabled(ctx context.Context, userID string, disabled bool, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var at *time.Time
		if disabled {
			at = &now
		}
		res, err := tx.ExecContext(ctx, s.rebind(`UPDATE users SET disabled_at = ? WHERE id = ?`), formatTimePtr(at), userID)
		if err := requireOneRow(res, err); err != nil {
			return err
		}
		if disabled {
			_, err = tx.ExecContext(ctx, s.rebind(`DELETE FROM sessions WHERE user_id = ?`), userID)
		}
		return err
	})
}

// DeleteUser removes a user with their memberships, shares and the workspaces only they
// belong to. It fails with ErrLastOwner while others depend on them as the only owner.
func (s *Store) DeleteUser(ctx context.Context, userID string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		ids, err := queryStrings(ctx, tx, s.rebind(`SELECT workspace_id FROM workspace_members WHERE user_id = ? ORDER BY workspace_id`), userID)
		if err != nil {
			return err
		}
		for _, ws := range ids {
			if err := s.lockWorkspace(ctx, tx, ws); err != nil {
				return err
			}
			var others int
			if err := tx.QueryRowContext(ctx, s.rebind(`SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ? AND user_id <> ?`),
				ws, userID).Scan(&others); err != nil {
				return err
			}
			if others == 0 {
				if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM workspaces WHERE id = ?`), ws); err != nil {
					return err
				}
				continue
			}
			owners, err := s.otherOwners(ctx, tx, ws, userID)
			if err != nil {
				return err
			}
			if owners == 0 {
				return ErrLastOwner
			}
		}
		res, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM users WHERE id = ?`), userID)
		return requireOneRow(res, err)
	})
}

// CountOwnedWorkspaces counts the workspaces userID owns.
func (s *Store) CountOwnedWorkspaces(ctx context.Context, userID string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT COUNT(*) FROM workspace_members WHERE user_id = ? AND role = 'owner'`), userID).Scan(&n)
	return n, err
}

// ListWorkspaceAuditEvents returns the member, share, invite and workspace events of a
// workspace with the acting person's name, newest first.
func (s *Store) ListWorkspaceAuditEvents(ctx context.Context, workspaceID string, limit int) ([]domain.AuditEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT e.id, e.user_id, e.actor_kind, e.action, e.detail, e.created_at, u.email, u.display_name
		FROM audit_events e JOIN users u ON u.id = e.user_id
		WHERE e.workspace_id = ? AND (e.action LIKE 'member.%' OR e.action LIKE 'share.%' OR e.action LIKE 'invite.%')
		ORDER BY e.created_at DESC, e.id DESC LIMIT ?
	`), workspaceID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.AuditEvent{}
	for rows.Next() {
		e := domain.AuditEvent{WorkspaceID: &workspaceID}
		var u domain.User
		var created string
		if err := rows.Scan(&e.ID, &e.UserID, &e.ActorKind, &e.Action, &e.Detail, &created, &u.Email, &u.DisplayName); err != nil {
			return nil, err
		}
		e.ActorName = u.Name()
		if e.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
