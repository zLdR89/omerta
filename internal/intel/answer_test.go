package intel_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/ai"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/intel"
	"github.com/zLdR89/omerta/internal/store"
)

func TestAnswerQuery(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(st.Migrate(ctx))
	u := &domain.User{Email: "a@example.test", PasswordHash: "x", Role: "admin"}
	must(st.CreateUser(ctx, u))
	ws := &domain.Workspace{Name: "W", DefaultCurrency: "EUR"}
	must(st.CreateWorkspace(ctx, ws, u.ID))
	must(st.SeedDefaultCategories(ctx, ws.ID))
	conn := &domain.Connection{WorkspaceID: ws.ID, Provider: "manual_import", Name: "I", Status: "active"}
	must(st.CreateConnection(ctx, conn))
	acct := &domain.Account{WorkspaceID: ws.ID, ConnectionID: conn.ID, Name: "Giro", Currency: "EUR", BalanceMinor: 12345}
	must(st.UpsertAccount(ctx, acct))
	food, err := st.GetCategoryByName(ctx, ws.ID, "Groceries")
	must(err)
	now := time.Date(2026, 5, 20, 9, 0, 0, 0, time.UTC)
	for i, b := range []struct {
		day, name string
		amount    int64
		cat       *string
	}{
		{"2026-05-01", "REWE Markt 1", -1000, &food.ID},
		{"2026-05-31", "Rewe sagt danke", -500, &food.ID}, // last day of the month counts
		{"2026-04-30", "REWE Markt 1", -700, &food.ID},
		{"2025-12-31", "Sample Shop", -9000, nil},
		{"2026-05-02", "Sample Shop", -2000, nil},
		{"2026-05-03", "Employer", 300000, nil},
	} {
		d, _ := time.Parse("2006-01-02", b.day)
		_, err := st.UpsertTransaction(ctx, &domain.Transaction{WorkspaceID: ws.ID, AccountID: acct.ID, DedupHash: fmt.Sprint(i), BookingDate: d,
			AmountMinor: b.amount, Currency: "EUR", CounterpartyName: b.name, CategoryID: b.cat, Status: "booked"})
		must(err)
	}
	for _, c := range []struct {
		q             ai.Query
		amount        int64
		count, groups int
	}{
		{ai.Query{Kind: "spending", Period: "this_month", Category: "Groceries"}, 1500, 2, 0},
		{ai.Query{Kind: "spending", Period: "last_month", Merchant: "REWE"}, 700, 1, 0},
		{ai.Query{Kind: "spending", Period: "last_year"}, 9000, 1, 0},
		{ai.Query{Kind: "spending", Period: "2026-05", GroupBy: "merchant"}, 3500, 3, 2},
		{ai.Query{Kind: "spending", Period: "this_year", GroupBy: "month"}, 4200, 4, 2},
		{ai.Query{Kind: "income", Period: "this_month"}, 300000, 1, 0},
		{ai.Query{Kind: "count", Period: "all", Merchant: "sample shop"}, 11000, 2, 0},
		{ai.Query{Kind: "largest", Period: "all"}, 9000, 1, 0},
		{ai.Query{Kind: "balance", Period: "all"}, 12345, 1, 0},
	} {
		a, err := intel.AnswerQuery(ctx, st, ws.ID, c.q, now)
		must(err)
		if len(a.Totals) != 1 || a.Totals[0].AmountMinor != c.amount || a.Totals[0].Count != c.count || len(a.Groups) != c.groups {
			t.Errorf("%+v: got %+v groups %+v, want %d (%d bookings, %d groups)", c.q, a.Totals, a.Groups, c.amount, c.count, c.groups)
		}
	}
	for _, q := range []ai.Query{{Kind: "none"}, {Kind: "spending", Period: "soon"}, {Kind: "spending", Period: "all", Category: "Nope"}, {Kind: "budget", Period: "this_month"}} {
		if _, err := intel.AnswerQuery(ctx, st, ws.ID, q, now); !errors.Is(err, intel.ErrNoAnswer) {
			t.Errorf("%+v: error %v, want no answer", q, err)
		}
	}
}
