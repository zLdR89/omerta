package banks

import "testing"

func TestClassifyAccount(t *testing.T) {
	cases := []struct {
		name string
		in   AccountFacts
		want string
	}{
		{"plain giro", AccountFacts{ReportedType: "checking", BankName: "ING", Product: "Girokonto", HasIBAN: true}, "checking"},
		{"nothing known", AccountFacts{}, "checking"},
		{"pocket", AccountFacts{ReportedType: "checking", BankName: "C24", Product: "C24 Pocket", HasIBAN: true}, "savings"},
		{"pocket compound", AccountFacts{ReportedType: "checking", BankName: "C24", Product: "C24 PocketZINS Smart"}, "savings"},
		{"compound", AccountFacts{ReportedType: "checking", BankName: "DKB", Product: "Tagesgeldkonto", HasIBAN: true}, "savings"},
		{"hyphenated", AccountFacts{ReportedType: "checking", BankName: "ING", Name: "Extra-Konto"}, "savings"},
		{"currency pocket", AccountFacts{ReportedType: "checking", Product: "Pocket", HasIBAN: true, CurrencyPocket: true}, "checking"},
		{"word part is no match", AccountFacts{ReportedType: "checking", Name: "Pocketmann"}, "checking"},
		{"Sparkasse is no savings account", AccountFacts{ReportedType: "checking", BankName: "Sparkasse", Product: "Sparkasse Giro"}, "checking"},
		{"wallet", AccountFacts{ReportedType: "checking", BankName: "PayPal"}, "wallet"},
		{"wallet reported as cash", AccountFacts{ReportedType: "cash", BankName: "PayPal (Europe)"}, "wallet"},
		{"wallet's card", AccountFacts{ReportedType: "card", BankName: "PayPal"}, "card"},
		{"masked card", AccountFacts{ReportedType: "checking", Name: "400000xxxxxx4242"}, "credit_card"},
		{"specific type stays", AccountFacts{ReportedType: "brokerage_cash", Product: "Savings"}, "brokerage_cash"},
	}
	for _, c := range cases {
		if got := ClassifyAccount(c.in); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestCardBrand(t *testing.T) {
	cases := []struct{ typ, bank, product, name, want string }{
		{"credit_card", "Openbank Pay", "Amazon Visa", "", "Amazon"},
		{"credit_card", "", "", "Amazon Visa •••• 4242", "Amazon"},
		{"card", "Landesbank", "ADAC Kreditkarte Gold", "", "ADAC"},
		{"card", "Some Bank", "Visa IKEA Card", "", "IKEA"},
		{"card", "Commerzbank", "Commerzbank Visa", "", ""},
		{"card", "C24 Bank", "C24 Mastercard", "", ""},
		{"card", "C24", "Visa Card", "", ""},
		{"checking", "Openbank Pay", "Amazon Visa", "", ""},
	}
	for _, c := range cases {
		if got := CardBrand(c.typ, c.bank, c.product, c.name); got != c.want {
			t.Errorf("CardBrand(%q, %q, %q, %q) = %q, want %q", c.typ, c.bank, c.product, c.name, got, c.want)
		}
	}
}
