package fx

import (
	"strings"
	"testing"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/intel"
)

func TestParseECBDailyXML(t *testing.T) {
	xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01" xmlns="http://www.ecb.int/vocabulary/2002-08-01/eurofxref">
  <Cube>
    <Cube time="2026-12-17">
      <Cube currency="USD" rate="1.0850"/>
      <Cube currency="CHF" rate="0.9425"/>
      <Cube currency="JPY" rate="164.20"/>
    </Cube>
  </Cube>
</gesmes:Envelope>`

	rates, err := ParseECBDailyXML(strings.NewReader(xmlData))
	if err != nil {
		t.Fatalf("ParseECBDailyXML: %v", err)
	}
	if len(rates) != 3 {
		t.Fatalf("expected 3 rates, got %d", len(rates))
	}
	byCur := map[string]domain.FXRate{}
	for _, r := range rates {
		byCur[r.QuoteCurrency] = r
	}
	if byCur["USD"].RateMicros != 1_085_000 || byCur["USD"].AsOfDate != "2026-12-17" {
		t.Fatalf("unexpected USD rate: %+v", byCur["USD"])
	}
	if byCur["CHF"].RateMicros != 942_500 {
		t.Fatalf("unexpected CHF rate: %+v", byCur["CHF"])
	}
	if byCur["JPY"].RateMicros != 164_200_000 {
		t.Fatalf("unexpected JPY rate: %+v", byCur["JPY"])
	}
}

func TestConvertMinorExactInteger(t *testing.T) {
	rates := []domain.FXRate{
		{BaseCurrency: "EUR", QuoteCurrency: "USD", RateMicros: 1_085_000, AsOfDate: "2026-12-17"},
		{BaseCurrency: "EUR", QuoteCurrency: "CHF", RateMicros: 940_000, AsOfDate: "2026-12-17"},
		{BaseCurrency: "EUR", QuoteCurrency: "JPY", RateMicros: 160_000_000, AsOfDate: "2026-12-17"},
	}

	// 100.00 EUR -> 108.50 USD
	got, ok := ConvertMinor(10000, "EUR", "USD", rates)
	if !ok || got != 10850 {
		t.Fatalf("EUR->USD: got %d (%v), want 10850", got, ok)
	}
	// 108.50 USD -> 100.00 EUR
	got, ok = ConvertMinor(10850, "USD", "EUR", rates)
	if !ok || got != 10000 {
		t.Fatalf("USD->EUR: got %d (%v), want 10000", got, ok)
	}
	// Negative amount preserves sign
	got, ok = ConvertMinor(-10850, "USD", "EUR", rates)
	if !ok || got != -10000 {
		t.Fatalf("negative USD->EUR: got %d (%v), want -10000", got, ok)
	}
	// Cross-rate: 108.50 USD -> 94.00 CHF
	got, ok = ConvertMinor(10850, "USD", "CHF", rates)
	if !ok || got != 9400 {
		t.Fatalf("USD->CHF: got %d (%v), want 9400", got, ok)
	}
	// 0-decimal currency: 10.00 EUR (1000 minor) -> 1600 JPY (1600 minor)
	got, ok = ConvertMinor(1000, "EUR", "JPY", rates)
	if !ok || got != 1600 {
		t.Fatalf("EUR->JPY: got %d (%v), want 1600", got, ok)
	}
	// 1600 JPY -> 10.00 EUR (1000 minor)
	got, ok = ConvertMinor(1600, "JPY", "EUR", rates)
	if !ok || got != 1000 {
		t.Fatalf("JPY->EUR: got %d (%v), want 1000", got, ok)
	}
	// Unknown currency returns ok=false
	if _, ok := ConvertMinor(1000, "AUD", "EUR", rates); ok {
		t.Fatalf("expected missing AUD rate to return ok=false")
	}
}

func TestConsolidateNetWorth(t *testing.T) {
	rates := []domain.FXRate{
		{BaseCurrency: "EUR", QuoteCurrency: "USD", RateMicros: 1_085_000, AsOfDate: "2026-12-17"},
	}
	entries := []intel.CurrencyNetWorth{
		{Currency: "EUR", CashBalanceMinor: 5000000, TotalNetWorthMinor: 5000000, AccountsCount: 2},
		{Currency: "USD", CashBalanceMinor: 1085000, TotalNetWorthMinor: 1085000, AccountsCount: 1}, // = 1000000 EUR minor (10,000 EUR)
	}

	cons := ConsolidateNetWorth(entries, "EUR", rates)
	if cons.TargetCurrency != "EUR" || cons.TotalNetWorthMinor != 6000000 || cons.AccountsCount != 3 || cons.AsOfDate != "2026-12-17" {
		t.Fatalf("unexpected consolidated net worth: %+v", cons)
	}
}
