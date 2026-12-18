package domain

import "testing"

func TestParseDecimalToMinor(t *testing.T) {
	tests := []struct {
		raw      string
		currency string
		want     int64
	}{
		{"12.34", "EUR", 1234},
		{"-12.34", "EUR", -1234},
		{"+0.99", "EUR", 99},
		{"1.234,56", "EUR", 123456},
		{"-1.234,56 €", "EUR", -123456},
		{"1,234.56", "USD", 123456},
		{"42", "EUR", 4200},
		{"42,5", "EUR", 4250},
		{"19,99-", "EUR", -1999},
		{"12.345", "EUR", 1235}, // rounds half up without floats
		{"500", "JPY", 500},
		{"1.234", "KWD", 1234},
	}

	for _, tc := range tests {
		got, err := ParseDecimalToMinor(tc.raw, tc.currency)
		if err != nil {
			t.Errorf("ParseDecimalToMinor(%q, %q) unexpected error: %v", tc.raw, tc.currency, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseDecimalToMinor(%q, %q) = %d, want %d", tc.raw, tc.currency, got, tc.want)
		}
	}

	invalid := []string{"", "abc", "12.3.4.5x", "€"}
	for _, raw := range invalid {
		if _, err := ParseDecimalToMinor(raw, "EUR"); err == nil {
			t.Errorf("ParseDecimalToMinor(%q) expected error, got nil", raw)
		}
	}
}

func TestFormatMinor(t *testing.T) {
	if got := FormatMinor(1234, "EUR"); got != "12.34 EUR" {
		t.Fatalf("got %q, want 12.34 EUR", got)
	}
	if got := FormatMinor(-5, "EUR"); got != "-0.05 EUR" {
		t.Fatalf("got %q, want -0.05 EUR", got)
	}
	if got := FormatMinor(500, "JPY"); got != "500 JPY" {
		t.Fatalf("got %q, want 500 JPY", got)
	}
}

func TestNormalizeCurrency(t *testing.T) {
	got, err := NormalizeCurrency(" eur ")
	if err != nil || got != "EUR" {
		t.Fatalf("NormalizeCurrency failed: got=%q err=%v", got, err)
	}
	if _, err := NormalizeCurrency("EURO"); err == nil {
		t.Fatal("expected error for 4-letter currency")
	}
}
