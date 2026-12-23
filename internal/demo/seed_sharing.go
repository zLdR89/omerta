package demo

import (
	"context"
	"fmt"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/store"
)

// DemoSharedAccountID is the account Sam shares with the demo visitor.
func DemoSharedAccountID() string { return demoID("acct:sam:travel") }

// DemoSamWorkspaceID is Sam's private workspace, which the visitor only sees one account of.
func DemoSamWorkspaceID() string { return demoID("ws:sam") }

// seedDemoSharing adds the other people of the demo (ADR-0012): Sam edits the visitor's
// workspace and shares one travel account from their own, Robin may look, and one invite is
// open. Their password hash is no valid hash, so nobody can sign in as them.
func seedDemoSharing(ctx context.Context, st *store.Store, vault *crypto.Vault, ownerID, wsID, alexID, samID string, today time.Time) error {
	const noLogin = "!"
	sam := &domain.User{ID: demoID("user:sam"), Email: "sam@omerta.local", DisplayName: "Sam", PasswordHash: noLogin, CreatedAt: today.AddDate(0, -8, 0)}
	robin := &domain.User{ID: demoID("user:robin"), Email: "robin@omerta.local", DisplayName: "Robin", PasswordHash: noLogin, CreatedAt: today.AddDate(0, -2, 0)}
	for _, u := range []*domain.User{sam, robin} {
		if err := st.CreateUser(ctx, u); err != nil {
			return fmt.Errorf("create demo user %s: %w", u.DisplayName, err)
		}
	}
	for _, m := range []domain.WorkspaceMember{
		{WorkspaceID: wsID, UserID: ownerID, Role: domain.RoleOwner, PersonID: &alexID, CreatedAt: today.AddDate(0, -12, 0)},
		{WorkspaceID: wsID, UserID: sam.ID, Role: domain.RoleEditor, PersonID: &samID, CreatedAt: today.AddDate(0, -8, 0)},
		{WorkspaceID: wsID, UserID: robin.ID, Role: domain.RoleViewer, CreatedAt: today.AddDate(0, -2, 0)},
	} {
		if err := st.AddWorkspaceMember(ctx, &m); err != nil {
			return fmt.Errorf("add demo member: %w", err)
		}
	}
	if err := seedSamWorkspace(ctx, st, vault, sam.ID, today); err != nil {
		return err
	}
	if err := st.CreateInvite(ctx, &domain.Invite{
		ID: demoID("invite:open"), Kind: domain.InviteWorkspace, SecretHash: auth.HashToken("omerta-demo-invite-never-redeemable"),
		WorkspaceID: &wsID, Role: domain.RoleViewer, CreatedBy: ownerID,
		CreatedAt: today.AddDate(0, 0, -1), ExpiresAt: today.AddDate(0, 0, 6),
	}); err != nil {
		return fmt.Errorf("create demo invite: %w", err)
	}
	for i, e := range []domain.AuditEvent{
		{UserID: sam.ID, Action: "invite.accepted", Detail: "workspace: editor", CreatedAt: today.AddDate(0, -8, 0)},
		{UserID: robin.ID, Action: "invite.accepted", Detail: "workspace: viewer", CreatedAt: today.AddDate(0, -2, 0)},
	} {
		e.ID, e.ActorKind, e.WorkspaceID = demoID(fmt.Sprintf("audit:sharing:%d", i)), "session", &wsID
		if err := st.CreateAuditEvent(ctx, &e); err != nil {
			return fmt.Errorf("create demo sharing audit event: %w", err)
		}
	}
	return nil
}

func seedSamWorkspace(ctx context.Context, st *store.Store, vault *crypto.Vault, samUserID string, today time.Time) error {
	ws := &domain.Workspace{ID: DemoSamWorkspaceID(), Name: "Personal", Kind: "personal", DefaultCurrency: "EUR", CreatedAt: today.AddDate(0, -8, 0)}
	if err := st.CreateWorkspace(ctx, ws, samUserID); err != nil {
		return fmt.Errorf("create Sam's workspace: %w", err)
	}
	cats, err := seedWorkspaceCategories(ctx, st, ws.ID, today)
	if err != nil {
		return err
	}
	synced := today.Add(-4 * time.Hour)
	conn := &domain.Connection{ID: demoID("conn:sam:csv"), WorkspaceID: ws.ID, Provider: "manual_import", Name: "CSV Import", Status: "active", LastSyncAt: &synced, CreatedAt: ws.CreatedAt}
	if err := st.CreateConnection(ctx, conn); err != nil {
		return fmt.Errorf("create Sam's connection: %w", err)
	}
	travel := &domain.Account{
		ID: DemoSharedAccountID(), WorkspaceID: ws.ID, ConnectionID: conn.ID, ExternalID: "sam-travel",
		Name: "Travel Fund", BankName: "DKB", Product: "Tagesgeld", IBANMasked: "•••• 3308", IBANHash: vault.HashIBAN("OMERTA-DEMO-SAM-TRAVEL-3308"),
		AccountType: "savings", Currency: "EUR", BalanceMinor: 214000, BalanceUpdatedAt: &synced, CreatedAt: ws.CreatedAt,
	}
	private := &domain.Account{
		ID: demoID("acct:sam:giro"), WorkspaceID: ws.ID, ConnectionID: conn.ID, ExternalID: "sam-giro",
		Name: "Sam Private Giro", BankName: "DKB", Product: "Girokonto", IBANMasked: "•••• 3301", IBANHash: vault.HashIBAN("OMERTA-DEMO-SAM-GIRO-3301"),
		AccountType: "checking", Currency: "EUR", BalanceMinor: 163020, BalanceUpdatedAt: &synced, CreatedAt: ws.CreatedAt,
	}
	for _, a := range []*domain.Account{travel, private} {
		if err := st.UpsertAccount(ctx, a); err != nil {
			return fmt.Errorf("create Sam's account: %w", err)
		}
	}

	n := 0
	add := func(acct *domain.Account, day time.Time, amount int64, who, text, cat string) error {
		n++
		id := demoID(fmt.Sprintf("tx:sam:%04d", n))
		tx := &domain.Transaction{
			ID: id, WorkspaceID: ws.ID, AccountID: acct.ID, ExternalID: fmt.Sprintf("sam-%04d", n), DedupHash: demoDedupHash(acct.ID, id),
			BookingDate: day, AmountMinor: amount, Currency: "EUR", CounterpartyName: who, RemittanceInfo: text, Status: "booked", CreatedAt: day,
		}
		if c := cats[cat]; c != "" {
			tx.CategoryID = &c
		}
		_, err := st.UpsertTransaction(ctx, tx)
		return err
	}
	for m := 5; m >= 0; m-- {
		if err := add(travel, anchoredMonthDate(today, m, 2), 25000, "Alex & Sam", "Travel fund, monthly share", "Transfer"); err != nil {
			return err
		}
		if err := add(private, anchoredMonthDate(today, m, 5), -4290, "Buchhandlung am Markt", "Private booking", "Shopping"); err != nil {
			return err
		}
	}
	for _, t := range []struct {
		monthsAgo, day int
		amount         int64
		who, text      string
	}{
		{4, 12, -38900, "Nordic Rail", "Two tickets Copenhagen"},
		{3, 9, -21400, "Hafen Hostel", "Three nights"},
		{1, 20, -9600, "Fjord Ferries", "Crossing with car"},
	} {
		if err := add(travel, anchoredMonthDate(today, t.monthsAgo, t.day), t.amount, t.who, t.text, "Transport"); err != nil {
			return err
		}
	}
	return st.GrantShare(ctx, travel.ID, DemoUserID(), domain.AccessView, samUserID, today.AddDate(0, -5, 0))
}
