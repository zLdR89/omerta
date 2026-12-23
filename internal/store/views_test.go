package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

// runViewsParitySuite covers saved combined views on SQLite and PostgreSQL.
func runViewsParitySuite(t *testing.T, st *Store) {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	user := func(name string) *domain.User {
		u := &domain.User{Email: name + "@views.example.test", DisplayName: name, PasswordHash: "!"}
		must(st.CreateUser(ctx, u))
		return u
	}
	alex, sam := user("alex"), user("sam")
	space := func(name string, owner *domain.User) *domain.Workspace {
		w := &domain.Workspace{Name: name, DefaultCurrency: "EUR"}
		must(st.CreateWorkspace(ctx, w, owner.ID))
		return w
	}
	own, home, sams := space("Alex", alex), space("Home", alex), space("Sam", sam)

	v := &domain.CombinedView{UserID: alex.ID, TargetCurrency: "EUR", Start: true, SourceIDs: []string{home.ID, own.ID}}
	must(st.SaveCombinedView(ctx, v))
	second := &domain.CombinedView{UserID: alex.ID, Name: "Second", TargetCurrency: "CHF", Start: true, SourceIDs: []string{own.ID}}
	must(st.SaveCombinedView(ctx, second))
	list, err := st.ListCombinedViews(ctx, alex.ID)
	must(err)
	if len(list) != 2 || list[0].ID != v.ID || list[0].Start || !list[1].Start || !slices.Equal(list[0].SourceIDs, []string{home.ID, own.ID}) || list[1].TargetCurrency != "CHF" {
		t.Fatalf("views: %+v", list)
	}
	v.Name, v.SourceIDs = "Us", []string{own.ID}
	must(st.SaveCombinedView(ctx, v))
	if got, err := st.GetCombinedView(ctx, alex.ID, v.ID); err != nil || got.Name != "Us" || !slices.Equal(got.SourceIDs, []string{own.ID}) {
		t.Fatalf("updated view: %+v %v", got, err)
	}

	// Another user's view is neither readable, writable nor deletable.
	if _, err := st.GetCombinedView(ctx, sam.ID, v.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("foreign view: %v", err)
	}
	stolen := *v
	stolen.UserID, stolen.Name = sam.ID, "stolen"
	if err := st.SaveCombinedView(ctx, &stolen); !errors.Is(err, ErrNotFound) {
		t.Errorf("foreign update: %v", err)
	}
	if err := st.DeleteCombinedView(ctx, sam.ID, v.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("foreign delete: %v", err)
	}

	// Access: member, share, nothing.
	conn := &domain.Connection{WorkspaceID: sams.ID, Provider: "manual_import", Name: "Bank", Status: "active"}
	must(st.CreateConnection(ctx, conn))
	shared := &domain.Account{WorkspaceID: sams.ID, ConnectionID: conn.ID, ExternalID: "a", Name: "Travel", Currency: "EUR"}
	must(st.UpsertAccount(ctx, shared))
	if _, err := st.SourceContext(ctx, sams.ID, alex.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("no access: %v", err)
	}
	must(st.GrantShare(ctx, shared.ID, alex.ID, domain.AccessView, sam.ID, v.CreatedAt))
	sctx, err := st.SourceContext(ctx, sams.ID, alex.ID)
	must(err)
	if sc := AccountScopeFrom(sctx); sc == nil || !slices.Equal(sc.AccountIDs, []string{shared.ID}) {
		t.Errorf("share scope: %+v", sc)
	}
	access, err := st.AccessibleSources(ctx, alex.ID)
	must(err)
	if len(access) != 3 || access[sams.ID].Kind != domain.SourceShare || access[sams.ID].Name != "" || access[home.ID].Kind != domain.SourceWorkspace {
		t.Errorf("accessible sources: %+v", access)
	}

	// Deleting a workspace takes it out of the views; the view stays.
	must(st.DeleteWorkspace(ctx, own.ID))
	if got, err := st.GetCombinedView(ctx, alex.ID, v.ID); err != nil || len(got.SourceIDs) != 0 {
		t.Errorf("view after its workspace is gone: %+v %v", got, err)
	}
	must(st.DeleteCombinedView(ctx, alex.ID, v.ID))
}

// runViewTransfersParitySuite covers transfer sides and decisions on both databases.
func runViewTransfersParitySuite(t *testing.T, st *Store) {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	u := &domain.User{Email: "decider@views.example.test", PasswordHash: "!"}
	must(st.CreateUser(ctx, u))
	ws := &domain.Workspace{Name: "Sides", DefaultCurrency: "EUR"}
	must(st.CreateWorkspace(ctx, ws, u.ID))
	conn := &domain.Connection{WorkspaceID: ws.ID, Provider: "manual_import", Name: "Bank", Status: "active"}
	must(st.CreateConnection(ctx, conn))
	acct := func(ext string) string {
		a := &domain.Account{WorkspaceID: ws.ID, ConnectionID: conn.ID, ExternalID: ext, Name: ext, Currency: "EUR"}
		must(st.UpsertAccount(ctx, a))
		return a.ID
	}
	first, second := acct("one"), acct("two")
	tx := func(account, key string, amount int64, transfer bool) string {
		x := &domain.Transaction{WorkspaceID: ws.ID, AccountID: account, DedupHash: key, BookingDate: time.Now().UTC(), AmountMinor: amount, Currency: "EUR", CounterpartyName: key, Status: "booked", IsInternalTransfer: transfer}
		_, err := st.UpsertTransaction(ctx, x)
		must(err)
		return x.ID
	}
	out, in, other := tx(first, "out", -500, false), tx(second, "in", 500, true), tx(second, "other", 500, false)
	tx(first, "zero", 0, false)

	sides, err := st.ListTransferSides(ctx, ws.ID)
	must(err)
	byID := map[string]domain.TransferSide{}
	for _, s := range sides {
		byID[s.ID] = s
	}
	if len(sides) != 3 || byID[out].AmountMinor != -500 || byID[out].AccountID != first || byID[out].Flagged || !byID[in].Flagged || byID[in].Counterparty != "in" || byID[in].Date.IsZero() {
		t.Fatalf("sides: %+v", sides)
	}
	scoped, err := st.ListTransferSides(WithAccountScope(ctx, &AccountScope{AccountIDs: []string{first}}), ws.ID)
	must(err)
	if len(scoped) != 1 || scoped[0].ID != out {
		t.Fatalf("a share sees sides of other accounts: %+v", scoped)
	}

	decisions := func() []domain.TransferDecision {
		t.Helper()
		list, err := st.ListTransferDecisions(ctx, u.ID)
		must(err)
		return list
	}
	must(st.SetTransferDecision(ctx, u.ID, domain.TransferDecision{OutID: out, InID: in}))
	must(st.SetTransferDecision(ctx, u.ID, domain.TransferDecision{OutID: out, InID: in, Confirmed: true}))
	must(st.SetTransferDecision(ctx, u.ID, domain.TransferDecision{OutID: out, InID: other, Confirmed: true}))
	if got := decisions(); len(got) != 1 || got[0] != (domain.TransferDecision{OutID: out, InID: other, Confirmed: true}) {
		t.Errorf("a booking has one confirmed partner: %+v", got)
	}
	must(st.SetTransferDecision(ctx, u.ID, domain.TransferDecision{OutID: out, InID: in}))
	must(st.ClearTransferDecision(ctx, u.ID, out, other))
	if got := decisions(); len(got) != 1 || got[0].InID != in || got[0].Confirmed {
		t.Errorf("decisions: %+v", got)
	}
	_, err = st.DB().ExecContext(ctx, st.rebind(`DELETE FROM transactions WHERE id = ?`), in)
	must(err)
	if got := decisions(); len(got) != 0 {
		t.Errorf("decision outlived its booking: %+v", got)
	}
}
