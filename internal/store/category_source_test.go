package store

import (
	"context"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

func runCategorySourceParitySuite(t *testing.T, st *Store) {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	u := &domain.User{Email: "category-source@example.test", PasswordHash: "x"}
	must(st.CreateUser(ctx, u))
	ws := &domain.Workspace{Name: "Category source", DefaultCurrency: "EUR"}
	must(st.CreateWorkspace(ctx, ws, u.ID))
	cat, other := &domain.Category{WorkspaceID: ws.ID, Name: "A"}, &domain.Category{WorkspaceID: ws.ID, Name: "B"}
	must(st.CreateCategory(ctx, cat))
	must(st.CreateCategory(ctx, other))
	conn := &domain.Connection{WorkspaceID: ws.ID, Provider: "manual_import", Name: "Import", Status: "active"}
	must(st.CreateConnection(ctx, conn))
	acct := &domain.Account{WorkspaceID: ws.ID, ConnectionID: conn.ID, ExternalID: "x", Name: "X", AccountType: "checking", Currency: "EUR"}
	must(st.UpsertAccount(ctx, acct))
	add := func(hash string, c *string) string {
		t.Helper()
		b := &domain.Transaction{WorkspaceID: ws.ID, AccountID: acct.ID, DedupHash: hash, BookingDate: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), AmountMinor: -100, CounterpartyName: "Shop", CategoryID: c}
		_, err := st.UpsertTransaction(ctx, b)
		must(err)
		return b.ID
	}
	check := func(id, wantCat, wantSource string) {
		t.Helper()
		rows, err := st.ListCategoryEvidence(ctx, ws.ID)
		must(err)
		for _, r := range rows {
			if r.ID == id && (r.CategoryID != wantCat || r.Source != wantSource) {
				t.Fatalf("got %q from %q, want %q from %q", r.CategoryID, r.Source, wantCat, wantSource)
			}
		}
	}

	a := add("a", nil)
	check(a, "", "")
	add("a", &cat.ID) // the same file again, now with categories
	check(a, cat.ID, CategoryFromImport)
	must(st.UpdateTransactionPatch(ctx, ws.ID, a, TransactionPatch{CategoryID: &other.ID}))
	check(a, other.ID, CategoryFromUser)
	add("a", &cat.ID)
	check(a, other.ID, CategoryFromUser)

	b, empty := add("b", nil), ""
	n, err := st.SetMerchantCategories(ctx, ws.ID, map[string]string{a: cat.ID, b: cat.ID})
	must(err)
	if n != 1 {
		t.Fatalf("changed %d bookings, want only the uncategorized one", n)
	}
	check(a, other.ID, CategoryFromUser)
	check(b, cat.ID, CategoryFromMerchant)
	must(st.UpdateTransactionPatch(ctx, ws.ID, b, TransactionPatch{CategoryID: &empty}))
	if n, err = st.SetMerchantCategories(ctx, ws.ID, map[string]string{b: cat.ID}); err != nil || n != 0 {
		t.Fatalf("a removed category came back: %d, %v", n, err)
	}
	add("b", &cat.ID) // neither does an import bring it back
	check(b, "", CategoryFromUser)
	must(st.InheritDuplicateCategories(ctx, ws.ID))
}
