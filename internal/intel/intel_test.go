package intel

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

func TestRuleEngineDeterministicPriority(t *testing.T) {
	catSub := "cat-subscriptions"
	rules := []domain.Rule{
		{
			Name:            "Streaming Rule",
			Priority:        10,
			Enabled:         true,
			MatchConditions: json.RawMessage(`{"counterparty_contains":"stream","direction":"debit"}`),
			Actions:         json.RawMessage(`{"assign_category_id":"` + catSub + `","rename_counterparty":"Stream Plus"}`),
		},
		{
			Name:            "Disabled Rule",
			Priority:        5,
			Enabled:         false,
			MatchConditions: json.RawMessage(`{"counterparty_contains":"stream"}`),
			Actions:         json.RawMessage(`{"rename_counterparty":"Should Not Apply"}`),
		},
	}

	tx := domain.Transaction{
		ID:               "tx-1",
		AmountMinor:      -1499,
		Currency:         "EUR",
		CounterpartyName: "Example Stream Co #9812",
		RemittanceInfo:   "Monthly plan",
	}

	got, changed := ApplyRules(tx, rules)
	if !changed {
		t.Fatal("expected rule to modify transaction")
	}
	if got.CategoryID == nil || *got.CategoryID != catSub {
		t.Fatalf("expected category %q, got %v", catSub, got.CategoryID)
	}
	if got.CounterpartyName != "Stream Plus" {
		t.Fatalf("expected renamed counterparty Stream Plus, got %q", got.CounterpartyName)
	}
}

func TestDetectRecurringContractsAndPriceIncrease(t *testing.T) {
	base := time.Date(2025, 10, 5, 0, 0, 0, 0, time.UTC)
	txs := []domain.Transaction{
		// Monthly streaming service with price hike from 12.99 to 14.99 EUR
		{ID: "1", BookingDate: base, AmountMinor: -1299, Currency: "EUR", CounterpartyName: "Cloud Stream GmbH", Status: "booked"},
		{ID: "2", BookingDate: base.AddDate(0, 1, 0), AmountMinor: -1299, Currency: "EUR", CounterpartyName: "Cloud Stream GmbH", Status: "booked"},
		{ID: "3", BookingDate: base.AddDate(0, 2, 0), AmountMinor: -1299, Currency: "EUR", CounterpartyName: "Cloud Stream GmbH", Status: "booked"},
		{ID: "4", BookingDate: base.AddDate(0, 3, 0), AmountMinor: -1499, Currency: "EUR", CounterpartyName: "Cloud Stream GmbH", Status: "booked"},
		// One-off coffee purchase (should NOT be detected)
		{ID: "5", BookingDate: base.AddDate(0, 1, 3), AmountMinor: -450, Currency: "EUR", CounterpartyName: "Corner Bakery", Status: "booked"},
		// Internal transfer (ignored)
		{ID: "6", BookingDate: base, AmountMinor: -50000, Currency: "EUR", CounterpartyName: "Own Savings", Status: "booked", IsInternalTransfer: true},
	}

	contracts, alerts := DetectRecurringContracts("ws-1", txs)
	if len(contracts) != 1 {
		t.Fatalf("expected 1 recurring contract, got %d: %+v", len(contracts), contracts)
	}
	c := contracts[0]
	if c.Interval != "monthly" || c.AmountMinor != 1499 || c.PreviousAmountMinor == nil || *c.PreviousAmountMinor != 1299 {
		t.Fatalf("unexpected contract details: %+v", c)
	}
	if c.ConfidenceScore < 70 {
		t.Fatalf("expected high confidence score, got %d", c.ConfidenceScore)
	}

	if len(alerts) != 1 {
		t.Fatalf("expected 1 price increase alert, got %d", len(alerts))
	}
	if alerts[0].DeltaMinor != 200 || alerts[0].IncreaseBps != 1539 {
		t.Fatalf("unexpected price increase alert: %+v", alerts[0])
	}
}

func TestSpendingSummaryAndCashflowForecast(t *testing.T) {
	catGroceries := "cat-1"
	cats := []domain.Category{{ID: catGroceries, Name: "Groceries"}}
	txs := []domain.Transaction{
		{AmountMinor: 300000, Currency: "EUR"},
		{AmountMinor: -12500, Currency: "EUR", CategoryID: &catGroceries},
		{AmountMinor: -50000, Currency: "EUR", IsInternalTransfer: true}, // must be excluded
	}

	summaries := ComputeSpendingSummary(txs, cats)
	if len(summaries) != 1 {
		t.Fatalf("expected 1 currency summary, got %d", len(summaries))
	}
	if summaries[0].InflowMinor != 300000 || summaries[0].OutflowMinor != 12500 || summaries[0].NetMinor != 287500 {
		t.Fatalf("unexpected spending summary: %+v", summaries[0])
	}

	now := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	dueSoon := now.AddDate(0, 0, 10)
	dueLater := now.AddDate(0, 0, 45)
	accounts := []domain.Account{
		{Currency: "EUR", BalanceMinor: 200000},
		{Currency: "EUR", BalanceMinor: 50000},
	}
	contracts := []domain.Contract{
		{ID: "c1", ProviderName: "Fiber GmbH", AmountMinor: 4999, Currency: "EUR", IntervalDays: 30, NextDueDate: &dueSoon, Status: "active"},
		{ID: "c2", ProviderName: "Annual Domain", AmountMinor: 1200, Currency: "EUR", IntervalDays: 365, NextDueDate: &dueLater, Status: "active"},
	}

	forecasts := ComputeCashflowForecast(accounts, contracts, now, 30)
	if len(forecasts) != 1 {
		t.Fatalf("expected 1 forecast, got %d", len(forecasts))
	}
	if forecasts[0].CurrentBalanceMinor != 250000 || forecasts[0].UpcomingFixedMinor != 4999 || forecasts[0].FreeToSpendMinor != 245001 {
		t.Fatalf("unexpected cashflow forecast: %+v", forecasts[0])
	}
}
