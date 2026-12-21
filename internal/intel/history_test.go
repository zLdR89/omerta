package intel

import (
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

func TestBalanceHistoryWalksBackFromToday(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	accts := []domain.Account{
		{ID: "a", Currency: "EUR", BalanceMinor: 100000},
		{ID: "b", Currency: "eur", BalanceMinor: 50000},
		{ID: "u", Currency: "USD", BalanceMinor: 700},
		{ID: "old", Currency: "EUR", BalanceMinor: 0}, // statement import, ended long ago
	}
	tx := func(acct string, y int, m time.Month, d int, amount int64, status string) domain.Transaction {
		return domain.Transaction{AccountID: acct, BookingDate: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), AmountMinor: amount, Status: status}
	}
	txs := []domain.Transaction{
		tx("a", 2026, 12, 2, 300000, "booked"), // salary this month
		tx("a", 2026, 12, 3, -20000, "booked"),
		tx("a", 2026, 12, 4, -10000, "booked"), // transfer out ...
		tx("b", 2026, 12, 4, 10000, "booked"),  // ... and in: no change in total
		tx("a", 2026, 11, 20, -5000, "booked"),
		tx("a", 2026, 12, 18, -999, "pending"),  // not in the balance yet
		tx("x", 2026, 12, 1, -123456, "booked"), // other account
		tx("old", 2026, 9, 1, 99999, "booked"),
	}
	got := ComputeBalanceHistory(accts, txs, 3, now)
	want := []MonthlyBalance{
		{"2026-10", "EUR", 150000 - 280000 + 5000},
		{"2026-10", "USD", 700},
		{"2026-11", "EUR", 150000 - 280000},
		{"2026-11", "USD", 700},
		{"2026-12", "EUR", 150000},
		{"2026-12", "USD", 700},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("row %d: got %+v want %+v", i, got[i], want[i])
		}
	}
}

func TestMonthlyCategorySpendNetsRefunds(t *testing.T) {
	food, salary := "cat-food", "cat-salary"
	cats := []domain.Category{{ID: food, Name: "Groceries"}, {ID: salary, Name: "Salary"}}
	d := time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)
	txs := []domain.Transaction{
		{BookingDate: d, Currency: "EUR", AmountMinor: -5000, CategoryID: &food},
		{BookingDate: d, Currency: "EUR", AmountMinor: 1000, CategoryID: &food},
		{BookingDate: d, Currency: "EUR", AmountMinor: 300000, CategoryID: &salary},
		{BookingDate: d, Currency: "EUR", AmountMinor: -700},
		{BookingDate: d, Currency: "EUR", AmountMinor: 900},
		{BookingDate: d, Currency: "EUR", AmountMinor: -40000, IsInternalTransfer: true},
	}
	got := ComputeMonthlyCategorySpend(txs, cats)
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if got[0].CategoryName != "Groceries" || got[0].OutflowMinor != 4000 || got[0].CategoryID == nil {
		t.Fatalf("groceries: %+v", got[0])
	}
	if got[1].CategoryID != nil || got[1].OutflowMinor != 700 {
		t.Fatalf("uncategorised: %+v", got[1])
	}
}
