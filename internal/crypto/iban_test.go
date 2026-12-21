package crypto

import (
	"strings"
	"testing"
)

// Only the synthetic test IBAN from AGENTS.md appears literally (leak gate allowlist).
const testIBAN = "DE89370400440532013000"

func TestValidIBAN(t *testing.T) {
	spaced := testIBAN[:4] + " " + testIBAN[4:8] + " " + testIBAN[8:]
	for _, s := range []string{testIBAN, spaced, strings.ToLower(testIBAN)} {
		if !ValidIBAN(s) {
			t.Errorf("%q should be valid", s)
		}
	}
	wrongCheck := testIBAN[:len(testIBAN)-1] + "1"
	for _, s := range []string{"", wrongCheck, testIBAN[:12], "user@example.org", "5837bec3-6171-31aa-a76d-24d03e9f128a", "1234567890123456"} {
		if ValidIBAN(s) {
			t.Errorf("%q should be invalid", s)
		}
	}
}

func TestCardNumberSuffix(t *testing.T) {
	if last4, ok := CardNumberSuffix("4111 1111 1111 1111"); !ok || last4 != "1111" {
		t.Fatalf("visa test number: %q %v", last4, ok)
	}
	for _, s := range []string{"4111111111111112", "434499xxxxxx2018", "12345", "DE89370400440532013000"} {
		if _, ok := CardNumberSuffix(s); ok {
			t.Errorf("%q must not count as a card number", s)
		}
	}
}

func TestAccountLabelIdentity(t *testing.T) {
	name, iban := AccountLabelIdentity("DE89370400440532013000")
	if iban != "DE89370400440532013000" || name != "DE89 **** **** **** 3000" {
		t.Fatalf("iban label: %q %q", name, iban)
	}
	name, iban = AccountLabelIdentity("4111111111111111")
	if iban != "" || name != "Card **** 1111" {
		t.Fatalf("card label: %q %q", name, iban)
	}
	name, iban = AccountLabelIdentity("Main account")
	if iban != "" || name != "Main account" {
		t.Fatalf("plain label: %q %q", name, iban)
	}
}

func TestExtractEmailAndHashIdentity(t *testing.T) {
	cases := map[string]string{
		"demo@omerta.local":          "demo@omerta.local",
		"PayPal (Demo@Omerta.Local)": "demo@omerta.local",
		"PayPal - user@example.org":  "user@example.org",
		"Main checking":              "",
		"not-an-email@":              "",
		"@missing-local.de":          "",
		"DE89370400440532013000":     "",
	}
	for input, want := range cases {
		if got := ExtractEmail(input); got != want {
			t.Errorf("ExtractEmail(%q) = %q, want %q", input, got, want)
		}
	}

	v, err := NewVault([]byte("01234567890123456789012345678901"))
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	h1 := v.HashIdentity("email", "Demo@Omerta.Local")
	h2 := v.HashIdentity("EMAIL", "  demo@omerta.local ")
	if h1 == "" || h1 != h2 {
		t.Fatalf("HashIdentity must normalize case/space: %q vs %q", h1, h2)
	}
	if h1 == v.HashIBAN("demo@omerta.local") {
		t.Fatal("HashIdentity must be domain-separated from HashIBAN")
	}
	if v.HashIdentity("email", "") != "" {
		t.Fatal("empty identity value must hash to empty string")
	}
}

func TestExtractMaskedCardLast4(t *testing.T) {
	cases := map[string]string{
		"Card **** 4242":                "4242",
		"411111xxxxxx9876":              "9876",
		"4546 **** **** 1234":           "1234",
		"Amazon Visa •••• 4242":         "4242",
		"4111 1111 1111 1111":           "1111",
		"DE89 **** **** **** 3000":      "",
		"DE89370400440532013000":        "",
		"Main Checking 2026":            "",
		"5837bec3-6171-31aa-a76d-12345": "",
	}
	for input, want := range cases {
		if got := ExtractMaskedCardLast4(input); got != want {
			t.Errorf("ExtractMaskedCardLast4(%q) = %q, want %q", input, got, want)
		}
	}
}
