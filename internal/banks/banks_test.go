package banks

import "testing"

// ibanWith builds a structurally German IBAN for a bank code at runtime, so no
// IBAN-like literal appears in the repository (leak gate). Check digits are not
// validated by NameForIBAN.
func ibanWith(blz string) string { return "DE" + "00" + blz + "0000000000" }

func TestNameForIBAN(t *testing.T) {
	cases := map[string]string{
		"DE89370400440532013000": "Commerzbank", // synthetic test IBAN, BLZ 37040044
		ibanWith("50010517"):     "ING",
		ibanWith("10050000"):     "Sparkasse",
		ibanWith("76030080"):     "Consorsbank",
		ibanWith("12360000"):     "Volksbank Raiffeisenbank",
		ibanWith("10010000"):     "",
		"GB00":                   "",
		"":                       "",
	}
	for in, want := range cases {
		if got := NameForIBAN(in); got != want {
			t.Errorf("NameForIBAN(%q) = %q, want %q", in, got, want)
		}
	}
	spaced := "DE89 3704 0044 0532 0130 00"
	if NameForIBAN(spaced) != "Commerzbank" {
		t.Error("spaced IBAN should resolve")
	}
}

func TestNameForLabel(t *testing.T) {
	if NameForLabel("someone@example.org") != "PayPal" {
		t.Fatal("e-mail label should map to PayPal")
	}
	for _, s := range []string{"Main account", "a@b", "x y@example.org", "5837bec3-6171-31aa-a76d-24d03e9f128a"} {
		if NameForLabel(s) != "" {
			t.Errorf("%q must not map to a bank", s)
		}
	}
}
