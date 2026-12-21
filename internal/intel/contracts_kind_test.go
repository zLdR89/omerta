package intel

import (
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

func booking(day time.Time, amount int64, cp string) domain.Transaction {
	return domain.Transaction{BookingDate: day, AmountMinor: amount, Currency: "EUR", CounterpartyName: cp, Status: "booked"}
}

func TestDetectsSalaryAsIncomeAndInsuranceYearly(t *testing.T) {
	start := time.Date(2025, 1, 28, 0, 0, 0, 0, time.UTC)
	var txs []domain.Transaction
	for i := 0; i < 6; i++ {
		// Salary varies a little month to month.
		txs = append(txs, booking(start.AddDate(0, i, 0), 320000+int64(i)*1500, "Synthetic Employer AG"))
	}
	txs = append(txs,
		booking(time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC), -18900, "Example Haftpflicht Versicherung"),
		booking(time.Date(2025, 3, 3, 0, 0, 0, 0, time.UTC), -19900, "Example Haftpflicht Versicherung"),
		// Two refunds a year apart are no income contract.
		booking(time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC), 2500, "Shop Refund"),
		booking(time.Date(2025, 5, 2, 0, 0, 0, 0, time.UTC), 2500, "Shop Refund"),
	)
	got, alerts := DetectRecurringContracts("ws", txs)
	byName := map[string]domain.Contract{}
	for _, c := range got {
		byName[c.ProviderName] = c
	}
	salary, ok := byName["Synthetic Employer AG"]
	if !ok || salary.Kind != domain.ContractKindIncome || salary.Interval != "monthly" || salary.AmountMinor != 327500 {
		t.Fatalf("salary: %+v (ok=%v)", salary, ok)
	}
	ins, ok := byName["Example Haftpflicht Versicherung"]
	if !ok || ins.Kind != domain.ContractKindExpense || ins.Interval != "yearly" || ins.AmountMinor != 19900 {
		t.Fatalf("insurance: %+v (ok=%v)", ins, ok)
	}
	if _, ok := byName["Shop Refund"]; ok {
		t.Fatal("two refunds must not become an income contract")
	}
	for _, a := range alerts {
		if a.ProviderName == "Synthetic Employer AG" {
			t.Fatal("a raise is no price increase")
		}
	}
	if MatchContractID(booking(start, 320000, "Synthetic Employer AG"), []domain.Contract{{ID: "inc", ProviderName: "Synthetic Employer AG", Currency: "EUR", Kind: domain.ContractKindIncome}}) != "inc" {
		t.Fatal("income bookings should link to the income contract")
	}
	if MatchContractID(booking(start, -100, "Synthetic Employer AG"), []domain.Contract{{ID: "inc", ProviderName: "Synthetic Employer AG", Currency: "EUR", Kind: domain.ContractKindIncome}}) != "" {
		t.Fatal("a cost must not link to an income contract")
	}
}

func TestContractLapsed(t *testing.T) {
	now := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	due := func(d time.Time) *time.Time { return &d }
	cases := []struct {
		c    domain.Contract
		want bool
	}{
		{domain.Contract{Status: "active", IntervalDays: 30, NextDueDate: due(now.AddDate(0, 0, -20))}, false},
		{domain.Contract{Status: "active", IntervalDays: 30, NextDueDate: due(now.AddDate(0, 0, -40))}, true},
		{domain.Contract{Status: "active", IntervalDays: 365, NextDueDate: due(now.AddDate(0, -5, 0))}, false},
		{domain.Contract{Status: "active", IntervalDays: 365, NextDueDate: due(now.AddDate(-1, 0, 0))}, true},
		{domain.Contract{Status: "paused", IntervalDays: 30, NextDueDate: due(now.AddDate(-2, 0, 0))}, false},
		{domain.Contract{Status: "active", IntervalDays: 30}, false},
	}
	for i, tc := range cases {
		if got := ContractLapsed(tc.c, now); got != tc.want {
			t.Errorf("case %d: got %v want %v", i, got, tc.want)
		}
	}
	// Lapsed contracts stay out of the forecast.
	stale := domain.Contract{Status: "active", AmountMinor: 9900, Currency: "EUR", IntervalDays: 30, NextDueDate: due(now.AddDate(-1, 0, 0))}
	fc := ComputeCashflowForecast(nil, []domain.Contract{stale}, now, 30)
	for _, f := range fc {
		if f.UpcomingFixedMinor != 0 {
			t.Fatalf("lapsed contract in forecast: %+v", f)
		}
	}
}

func TestInferContract(t *testing.T) {
	q := []domain.Transaction{
		booking(time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC), -6000, "Example Rundfunk"),
		booking(time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC), -6000, "Example Rundfunk"),
		booking(time.Date(2026, 7, 15, 0, 0, 0, 0, time.UTC), -6120, "Example Rundfunk"),
	}
	c, err := InferContract("ws", q)
	if err != nil || c.Interval != "quarterly" || c.AmountMinor != 6120 || c.Kind != domain.ContractKindExpense ||
		c.NextDueDate == nil || !c.NextDueDate.Equal(time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC)) || c.DetectionSource != "manual" {
		t.Fatalf("quarterly: %+v %v", c, err)
	}
	one, err := InferContract("ws", []domain.Transaction{booking(time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC), 250000, "Synthetic Employer AG")})
	if err != nil || one.Interval != "monthly" || one.Kind != domain.ContractKindIncome {
		t.Fatalf("single income: %+v %v", one, err)
	}
	if _, err := InferContract("ws", []domain.Transaction{q[0], booking(q[1].BookingDate, 100, "x")}); err == nil {
		t.Fatal("mixed costs and income must fail")
	}
}
