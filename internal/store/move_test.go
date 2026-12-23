package store

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

// runMoveParitySuite covers moving accounts: categories by name, transfers whose other side
// stays behind, and a preview that changes nothing.
func runMoveParitySuite(t *testing.T, st *Store) {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	u := &domain.User{Email: "mover@example.com", PasswordHash: "x"}
	must(st.CreateUser(ctx, u))
	friend := &domain.User{Email: "mover-friend@example.com", PasswordHash: "x"}
	must(st.CreateUser(ctx, friend))
	src, dst := &domain.Workspace{Name: "Mine"}, &domain.Workspace{Name: "Ours"}
	must(st.CreateWorkspace(ctx, src, u.ID))
	must(st.CreateWorkspace(ctx, dst, u.ID))
	cat := func(ws, name string, parent *string) *domain.Category {
		t.Helper()
		c := &domain.Category{WorkspaceID: ws, Name: name, ParentID: parent, Icon: "x", Color: "#112233"}
		must(st.CreateCategory(ctx, c))
		return c
	}
	food := cat(src.ID, "Move Food", nil)
	home := cat(src.ID, "Move Home", nil)
	garden := cat(src.ID, "Move Garden", &home.ID)
	unused := cat(src.ID, "Move Unused", nil)
	dstFood := cat(dst.ID, "move food", nil) // names match without regard to case

	conn := &domain.Connection{WorkspaceID: src.ID, Provider: "enable_banking", Name: "Bank", Status: "active", EncryptedConfig: "secret"}
	must(st.CreateConnection(ctx, conn))
	person := &domain.Person{WorkspaceID: src.ID, Name: "Alex"}
	must(st.CreatePerson(ctx, person))
	contract := &domain.Contract{WorkspaceID: src.ID, Name: "Rent", ProviderName: "Rent", AmountMinor: -500, Currency: "EUR", Interval: "monthly", Status: "active"}
	must(st.CreateContract(ctx, contract))
	acct := func(ext string, p *string) *domain.Account {
		t.Helper()
		a := &domain.Account{WorkspaceID: src.ID, ConnectionID: conn.ID, ExternalID: ext, Name: ext, AccountType: "checking", Currency: "EUR", PersonID: p}
		must(st.UpsertAccount(ctx, a))
		return a
	}
	giro, joint, savings := acct("mv-giro", nil), acct("mv-joint", &person.ID), acct("mv-savings", nil)

	day := func(d int) time.Time { return time.Date(2026, 5, d, 0, 0, 0, 0, time.UTC) }
	book := func(a *domain.Account, ref string, d int, amount int64, category *domain.Category, transfer bool, mod func(*domain.Transaction)) string {
		t.Helper()
		x := &domain.Transaction{
			WorkspaceID: src.ID, AccountID: a.ID, ExternalID: ref, DedupHash: "mv-" + ref, BatchID: "b",
			BookingDate: day(d), AmountMinor: amount, Currency: "EUR", Status: "booked", IsInternalTransfer: transfer,
		}
		if category != nil {
			x.CategoryID = &category.ID
		}
		if mod != nil {
			mod(x)
		}
		if _, err := st.UpsertTransaction(ctx, x); err != nil {
			t.Fatal(err)
		}
		return x.ID
	}
	txFood := book(joint, "food", 1, -1000, food, false, nil)
	txGarden := book(joint, "garden", 2, -2000, garden, false, func(x *domain.Transaction) {
		x.ContractID, x.PersonID = &contract.ID, &person.ID
	})
	jointIn := book(joint, "in", 4, 30000, nil, true, nil)
	giroOut := book(giro, "out", 3, -30000, nil, true, nil)
	// This pair stays together in the source workspace and must keep its mark.
	giroSave, savingsIn := book(giro, "save", 3, -5000, nil, true, nil), book(savings, "saved", 3, 5000, nil, true, nil)
	// A mark without any other side is the user's own.
	own := book(joint, "own", 20, -777, nil, true, nil)
	must(st.GrantShare(ctx, joint.ID, friend.ID, domain.AccessView, u.ID, time.Now()))

	reenc := func(ct, _, _ string) (string, error) { return ct + "+", nil }
	snapshot := func(ws string) []domain.Transaction {
		t.Helper()
		l, err := st.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: ws, Unlimited: true})
		must(err)
		slices.SortFunc(l, func(a, b domain.Transaction) int { return slices.Compare([]byte(a.ID), []byte(b.ID)) })
		return l
	}
	before := snapshot(src.ID)
	preview, err := st.MoveAccountToWorkspace(ctx, src.ID, joint.ID, dst.ID, reenc, true)
	must(err)
	want := &domain.MoveResult{
		DryRun: true, Accounts: 1, Transactions: 4, Categorized: 2,
		CategoriesMatched: []string{"Move Food"}, CategoriesCreated: []string{"Move Home", "Move Garden"},
		ContractsCleared: 1, PersonsCleared: 1, AccountPersonsCleared: 1, TransfersReopened: 2, SharesEnded: 1,
	}
	if !reflect.DeepEqual(preview, want) {
		t.Fatalf("preview:\n got %+v\nwant %+v", preview, want)
	}
	if !reflect.DeepEqual(before, snapshot(src.ID)) || len(snapshot(dst.ID)) != 0 {
		t.Fatal("a preview must not change anything")
	}
	if cats, _ := st.ListCategories(ctx, dst.ID); slices.ContainsFunc(cats, func(c domain.Category) bool { return c.Name == "Move Home" }) {
		t.Fatal("a preview must not create categories")
	}

	got, err := st.MoveAccountToWorkspace(ctx, src.ID, joint.ID, dst.ID, reenc, false)
	must(err)
	want.DryRun = false
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("move differs from its preview:\n got %+v\nwant %+v", got, want)
	}

	cats, err := st.ListCategories(ctx, dst.ID)
	must(err)
	byName := map[string]domain.Category{}
	for _, c := range cats {
		byName[c.Name] = c
	}
	if _, ok := byName[unused.Name]; ok {
		t.Error("unused categories must not be copied")
	}
	newHome, newGarden := byName["Move Home"], byName["Move Garden"]
	if newGarden.ParentID == nil || *newGarden.ParentID != newHome.ID || newGarden.Color != "#112233" {
		t.Errorf("created category lost its parent or look: %+v", newGarden)
	}
	check := func(ws, id string, category *string, transfer bool) {
		t.Helper()
		x, err := st.GetTransaction(ctx, ws, id)
		must(err)
		if !reflect.DeepEqual(x.CategoryID, category) || x.IsInternalTransfer != transfer || (ws == dst.ID && (x.ContractID != nil || x.PersonID != nil)) {
			t.Errorf("%s: got category %v transfer %v contract %v person %v", x.ExternalID, x.CategoryID, x.IsInternalTransfer, x.ContractID, x.PersonID)
		}
	}
	check(dst.ID, txFood, &dstFood.ID, false)
	check(dst.ID, txGarden, &newGarden.ID, false)
	check(dst.ID, jointIn, nil, false)
	check(dst.ID, own, nil, true)
	check(src.ID, giroOut, nil, false)
	check(src.ID, giroSave, nil, true)
	check(src.ID, savingsIn, nil, true)
	if n, _ := st.ListSharedEntries(ctx, friend.ID); len(n) != 0 {
		t.Error("a move ends the shares of the account")
	}

	// Moving the connection takes the accounts left in its workspace; their pair stays marked.
	res, err := st.MoveConnectionToWorkspace(ctx, src.ID, conn.ID, dst.ID, reenc, false)
	must(err)
	if res.Accounts != 2 || res.TransfersReopened != 0 || !res.ConnectionMoved {
		t.Fatalf("connection move: %+v", res)
	}
	check(dst.ID, giroSave, nil, true)

	// A connection that lives in a third workspace keeps its credentials there.
	third := &domain.Workspace{Name: "Third"}
	must(st.CreateWorkspace(ctx, third, u.ID))
	for _, a := range []*domain.Account{giro, joint, savings} {
		if _, err := st.DB().ExecContext(ctx, st.rebind(`UPDATE accounts SET workspace_id = ? WHERE id = ?`), src.ID, a.ID); err != nil {
			t.Fatal(err)
		}
	}
	for _, a := range []*domain.Account{giro, joint, savings} {
		res, err := st.MoveAccountToWorkspace(ctx, src.ID, a.ID, third.ID, reenc, false)
		must(err)
		if res.ConnectionMoved {
			t.Fatal("moving an account must not take a connection out of another workspace")
		}
	}
	if _, err := st.GetConnection(ctx, dst.ID, conn.ID); err != nil {
		t.Fatalf("connection left its workspace: %v", err)
	}
	if _, err := st.MoveAccountToWorkspace(ctx, src.ID, giro.ID, dst.ID, reenc, true); err != ErrNotFound {
		t.Fatalf("an account of another workspace must look unknown: %v", err)
	}
}

func TestSplitTransfersFollowsDuplicateCopies(t *testing.T) {
	d := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	// The live account moves; its import copy and the other side stay together.
	txs := []moveTx{
		{id: "live", accountID: "a", currency: "EUR", amount: -100, date: d, transfer: true, moving: true},
		{id: "copy", accountID: "b", currency: "EUR", amount: -100, date: d, transfer: true, duplicateOf: "live"},
		{id: "other", accountID: "c", currency: "EUR", amount: 100, date: d, transfer: true},
	}
	if got := splitTransfers(txs); !reflect.DeepEqual(got, []string{"live"}) {
		t.Fatalf("got %v", got)
	}
	// Too far apart is no pair: the marks are the user's own.
	txs = []moveTx{
		{id: "x", accountID: "a", currency: "EUR", amount: -100, date: d, transfer: true, moving: true},
		{id: "y", accountID: "c", currency: "EUR", amount: 100, date: d.AddDate(0, 0, 4), transfer: true},
	}
	if got := splitTransfers(txs); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}
