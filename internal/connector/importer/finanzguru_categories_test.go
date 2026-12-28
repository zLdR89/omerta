package importer

import "testing"

func TestFinanzguruCategory(t *testing.T) {
	for _, c := range []struct{ sub, main, want string }{
		{"Lebensmittel", "Lebenshaltung", "Groceries"},
		{"KFZ-Versicherung", "Auto & Mobilität", "Insurance"},
		{"Tanken", "Auto & Mobilität", "Transport"},
		{"", "Wohnen & Haushalt", "Housing"},
		{"Mieteinnahmen", "Einnahmen", "Income"},
		{"Interessen", "Sonstiges", ""},
		{"Geldautomat", "Sonstiges", ""},
		{"", "", ""},
	} {
		if got := finanzguruCategory(c.sub, c.main); got != c.want {
			t.Errorf("%q / %q = %q, want %q", c.sub, c.main, got, c.want)
		}
	}
}
