package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

// runMembersParitySuite covers members, invites, shares and users on SQLite and PostgreSQL.
func runMembersParitySuite(t *testing.T, st *Store) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	want := func(err, target error) {
		t.Helper()
		if !errors.Is(err, target) {
			t.Fatalf("got %v, want %v", err, target)
		}
	}
	user := func(name string) *domain.User {
		u := &domain.User{Email: name + "@members.test", PasswordHash: "x", Role: "user"}
		must(st.CreateUser(ctx, u))
		return u
	}
	owner, editor, guest := user("mo"), user("ed"), user("gia")
	if got := (domain.User{Email: "mo@members.test"}).Name(); got != "mo" {
		t.Fatalf("name without display name = %q", got)
	}
	must(st.SetDisplayName(ctx, owner.ID, "Mo"))
	ws := &domain.Workspace{Name: "Home"}
	must(st.CreateWorkspace(ctx, ws, owner.ID))
	for _, u := range []*domain.User{editor, guest} {
		must(st.CreateWorkspace(ctx, &domain.Workspace{Name: "Own " + u.Email}, u.ID))
	}
	pMo, pEd := &domain.Person{WorkspaceID: ws.ID, Name: "Mo"}, &domain.Person{WorkspaceID: ws.ID, Name: "Ed"}
	must(st.CreatePerson(ctx, pMo))
	must(st.CreatePerson(ctx, pEd))
	conn := &domain.Connection{WorkspaceID: ws.ID, Provider: "manual_import", Name: "m", Status: "active"}
	must(st.CreateConnection(ctx, conn))
	var accts []string
	for _, n := range []string{"a", "b", "c"} {
		a := &domain.Account{WorkspaceID: ws.ID, ConnectionID: conn.ID, ExternalID: n, Name: n, Currency: "EUR", AccountType: "checking"}
		must(st.UpsertAccount(ctx, a))
		accts = append(accts, a.ID)
	}

	invite := func(hash string, i domain.Invite) *domain.Invite {
		i.SecretHash, i.CreatedBy, i.CreatedAt, i.ExpiresAt = hash, owner.ID, now, now.Add(time.Hour)
		if i.Kind != domain.InviteServer && i.Kind != domain.InvitePasswordReset {
			i.WorkspaceID = &ws.ID
		}
		must(st.CreateInvite(ctx, &i))
		return &i
	}

	// Workspace invite: carries role and person, works once.
	invite("h1", domain.Invite{Kind: domain.InviteWorkspace, Role: domain.RoleEditor, PersonID: &pEd.ID})
	_, err := st.RedeemInvite(ctx, Redemption{SecretHash: "nope", Now: now, UserID: editor.ID})
	want(err, ErrInviteInvalid)
	_, err = st.RedeemInvite(ctx, Redemption{SecretHash: "h1", Now: now.Add(2 * time.Hour), UserID: editor.ID})
	want(err, ErrInviteInvalid)
	_, err = st.RedeemInvite(ctx, Redemption{SecretHash: "h1", Now: now, UserID: owner.ID})
	want(err, ErrAlreadyMember) // and the invite stays usable
	_, err = st.RedeemInvite(ctx, Redemption{SecretHash: "h1", Now: now, UserID: editor.ID})
	must(err)
	_, err = st.RedeemInvite(ctx, Redemption{SecretHash: "h1", Now: now, UserID: guest.ID})
	want(err, ErrInviteInvalid)
	members, err := st.ListMembers(ctx, ws.ID)
	must(err)
	if len(members) != 2 || members[0].Name != "Mo" || members[1].Role != domain.RoleEditor || members[1].PersonID == nil || *members[1].PersonID != pEd.ID {
		t.Fatalf("members = %+v", members)
	}

	// One member per person; the last owner stays.
	want(st.UpdateMember(ctx, ws.ID, owner.ID, MemberPatch{PersonID: &pEd.ID}), ErrPersonTaken)
	must(st.UpdateMember(ctx, ws.ID, owner.ID, MemberPatch{PersonID: &pMo.ID}))
	role := domain.RoleViewer
	want(st.UpdateMember(ctx, ws.ID, owner.ID, MemberPatch{Role: &role}), ErrLastOwner)
	want(st.RemoveMember(ctx, ws.ID, owner.ID), ErrLastOwner)
	want(st.UpdateMember(ctx, ws.ID, guest.ID, MemberPatch{Role: &role}), ErrNotFound)
	must(st.DeletePerson(ctx, ws.ID, pMo.ID))
	if m, err := st.GetWorkspaceMembership(ctx, ws.ID, owner.ID); err != nil || m.PersonID != nil {
		t.Fatalf("deleting a person clears the link: %+v %v", m, err)
	}

	// Share invite: only primary accounts of the workspace, all or nothing.
	bad := &domain.Invite{Kind: domain.InviteShare, SecretHash: "bad", WorkspaceID: &ws.ID, Access: domain.AccessView, AccountIDs: []string{accts[0], "unknown"}, CreatedBy: owner.ID, ExpiresAt: now.Add(time.Hour)}
	want(st.CreateInvite(ctx, bad), ErrNotFound)
	invite("h2", domain.Invite{Kind: domain.InviteShare, Access: domain.AccessEdit, AccountIDs: accts[:2]})
	open, err := st.ListOpenInvites(ctx, ws.ID, now)
	must(err)
	if len(open) != 1 || len(open[0].AccountIDs) != 2 {
		t.Fatalf("open invites = %+v", open)
	}
	_, err = st.RedeemInvite(ctx, Redemption{SecretHash: "h2", Now: now, UserID: guest.ID})
	must(err)
	scope, err := st.ShareScope(ctx, ws.ID, guest.ID)
	must(err)
	if len(scope.AccountIDs) != 2 || !scope.Edit[accts[0]] {
		t.Fatalf("scope = %+v", scope)
	}
	must(st.UpdateShare(ctx, ws.ID, guest.ID, domain.AccessView, []string{accts[1], accts[2]}, owner.ID))
	shares, err := st.ListShares(ctx, ws.ID)
	must(err)
	if len(shares) != 1 || shares[0].Access != domain.AccessView || len(shares[0].Accounts) != 2 {
		t.Fatalf("shares = %+v", shares)
	}
	want(st.UpdateShare(ctx, ws.ID, guest.ID, "", []string{"unknown"}, owner.ID), ErrNotFound)
	entries, err := st.ListSharedEntries(ctx, guest.ID)
	must(err)
	if len(entries) != 1 || entries[0].SharedBy != "Mo" || !slices.Contains(entries[0].AccountIDs, accts[2]) {
		t.Fatalf("entries = %+v", entries)
	}
	list, err := st.ListAccounts(WithAccountScope(ctx, scope), ws.ID)
	must(err)
	if len(list) != 2 || list[0].ConnectionID != "" {
		t.Fatalf("scoped accounts = %+v", list)
	}
	if _, err := st.ListConnections(WithAccountScope(ctx, scope), ws.ID); !errors.Is(err, ErrOutOfScope) {
		t.Fatalf("connections in a share: %v", err)
	}
	if list, err := st.ListAccounts(WithAccountScope(ctx, &AccountScope{}), ws.ID); err != nil || len(list) != 0 {
		t.Fatalf("an empty scope shows nothing: %+v %v", list, err)
	}

	// Becoming a member replaces the share.
	invite("h3", domain.Invite{Kind: domain.InviteWorkspace, Role: domain.RoleOwner})
	_, err = st.RedeemInvite(ctx, Redemption{SecretHash: "h3", Now: now, UserID: guest.ID})
	must(err)
	_, err = st.ShareScope(ctx, ws.ID, guest.ID)
	want(err, ErrNotFound)

	// Removing a member revokes their tokens for the workspace and the invites they made.
	own, err := st.ListWorkspacesForUser(ctx, guest.ID)
	must(err)
	tokHere := &domain.APIToken{UserID: guest.ID, WorkspaceID: ws.ID, Name: "here", TokenHash: "t1", Scopes: []string{"read:*"}, PIIMode: "strict"}
	other := own[0].ID
	if other == ws.ID {
		other = own[1].ID
	}
	tokBoth := &domain.APIToken{UserID: guest.ID, WorkspaceID: other, WorkspaceIDs: []string{other, ws.ID}, Name: "both", TokenHash: "t2", Scopes: []string{"read:*"}, PIIMode: "strict"}
	must(st.CreateAPIToken(ctx, tokHere))
	must(st.CreateAPIToken(ctx, tokBoth))
	byGuest := &domain.Invite{Kind: domain.InviteWorkspace, SecretHash: "h4", WorkspaceID: &ws.ID, Role: domain.RoleViewer, CreatedBy: guest.ID, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	must(st.CreateInvite(ctx, byGuest))
	must(st.RemoveMember(ctx, ws.ID, guest.ID))
	if tok, err := st.GetAPITokenByHash(ctx, "t1"); err != nil || tok.RevokedAt == nil {
		t.Fatalf("token for the workspace must be revoked: %+v %v", tok, err)
	}
	if tok, err := st.GetAPITokenByHash(ctx, "t2"); err != nil || tok.RevokedAt != nil || !slices.Equal(tok.WorkspaceIDs, []string{other}) {
		t.Fatalf("other token keeps its own workspace only: %+v %v", tok, err)
	}
	_, err = st.OpenInvite(ctx, "h4", now)
	want(err, ErrInviteInvalid)

	// Server invite: new users only, with a private workspace.
	admin := &domain.User{Email: "admin@members.test", PasswordHash: "x", Role: "admin"}
	must(st.CreateUser(ctx, admin))
	srv := &domain.Invite{Kind: domain.InviteServer, SecretHash: "h5", CreatedBy: admin.ID, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	must(st.CreateInvite(ctx, srv))
	_, err = st.RedeemInvite(ctx, Redemption{SecretHash: "h5", Now: now, UserID: guest.ID})
	want(err, ErrInviteNewAccount)
	nu := &domain.User{Email: "new@members.test", PasswordHash: "x"}
	dev := &domain.Device{Name: "Phone", TokenHash: "devhash-members", TokenPrefix: "omrd_x"}
	_, err = st.RedeemInvite(ctx, Redemption{SecretHash: "h5", Now: now, NewUser: nu, NewWorkspace: &domain.Workspace{Name: "Personal"}, Device: dev})
	must(err)
	if n, err := st.CountOwnedWorkspaces(ctx, nu.ID); err != nil || n != 1 || dev.UserID != nu.ID {
		t.Fatalf("new user: owned=%d device=%+v err=%v", n, dev, err)
	}

	// Password reset: replaces older links, ends sessions, works once.
	must(st.CreateSession(ctx, &domain.Session{UserID: nu.ID, TokenHash: "sess-members", ExpiresAt: now.Add(time.Hour)}))
	reset := func(hash string) {
		must(st.CreateInvite(ctx, &domain.Invite{Kind: domain.InvitePasswordReset, SecretHash: hash, UserID: &nu.ID, CreatedBy: admin.ID, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}))
	}
	reset("r1")
	reset("r2")
	_, err = st.RedeemPasswordReset(ctx, "r1", "new", now)
	want(err, ErrInviteInvalid)
	_, err = st.RedeemPasswordReset(ctx, "r2", "new", now)
	must(err)
	if _, err := st.GetSessionByHash(ctx, "sess-members"); err == nil {
		t.Fatal("a reset must end sessions")
	}

	// Disabling and deleting users.
	must(st.SetUserDisabled(ctx, nu.ID, true, now))
	if u, err := st.GetUserByID(ctx, nu.ID); err != nil || u.DisabledAt == nil {
		t.Fatalf("disabled user = %+v %v", u, err)
	}
	must(st.SetUserDisabled(ctx, nu.ID, false, now))
	want(st.DeleteUser(ctx, owner.ID), ErrLastOwner)
	must(st.DeleteUser(ctx, nu.ID))
	users, err := st.ListUsers(ctx)
	must(err)
	if slices.ContainsFunc(users, func(u UserSummary) bool { return u.ID == nu.ID }) {
		t.Fatal("deleted user still listed")
	}
	must(st.DeleteUser(ctx, editor.ID))
	must(st.DeleteUser(ctx, owner.ID)) // alone now: the workspace goes with them
	_, err = st.GetWorkspace(ctx, ws.ID)
	want(err, ErrNotFound)
}
