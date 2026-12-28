package importer

import (
	"strings"
	"unicode"
)

// finanzguruWords maps parts of Finanzguru's German category names to Omerta's default
// categories. The first match wins, so specific words come first. Names without a clear
// counterpart stay uncategorized instead of being guessed.
var finanzguruWords = []struct{ word, category string }{
	{"einnahme", "Income"}, {"umbuchung", "Transfer"}, {"kreditkartenabrechnung", "Transfer"},
	{"lebensmittel", "Groceries"}, {"supermarkt", "Groceries"}, {"drogerie", "Groceries"},
	{"restaurant", "Dining"}, {"gastronomie", "Dining"}, {"lieferdienst", "Dining"}, {"essen", "Dining"},
	{"versicherung", "Insurance"},
	{"internet", "Telecom"}, {"telefon", "Telecom"}, {"mobilfunk", "Telecom"}, {"kommunikation", "Telecom"},
	{"strom", "Utilities"}, {"energie", "Utilities"}, {"nebenkosten", "Utilities"}, {"heizung", "Utilities"},
	{"miete", "Housing"}, {"wohnen", "Housing"}, {"immobilie", "Housing"},
	{"tanken", "Transport"}, {"mobilität", "Transport"}, {"nahverkehr", "Transport"}, {"verkehrsmittel", "Transport"}, {"auto", "Transport"},
	{"streaming", "Subscriptions"}, {"abonnement", "Subscriptions"}, {"abos", "Subscriptions"},
	{"gesundheit", "Health"}, {"apotheke", "Health"}, {"arzt", "Health"},
	{"steuer", "Taxes & Fees"}, {"gebühr", "Taxes & Fees"},
	{"shopping", "Shopping"}, {"kleidung", "Shopping"}, {"elektronik", "Shopping"},
	{"gehalt", "Income"}, {"lohn", "Income"},
}

// finanzguruCategory returns the Omerta category for a row, or "". The subcategory is more
// precise and goes first.
func finanzguruCategory(sub, main string) string {
	for _, name := range []string{sub, main} {
		name = strings.ToLower(name)
		words := strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) })
		for _, w := range finanzguruWords {
			if hasWord(name, words, w.word) {
				return w.category
			}
		}
	}
	return ""
}

// hasWord finds long words anywhere ("Kfz-Versicherung"), short ones only at the start of a
// word: "Interessen" is not "Essen" and "Geldautomat" not "Auto".
func hasWord(name string, words []string, word string) bool {
	if len(word) > 6 {
		return strings.Contains(name, word)
	}
	for _, w := range words {
		if strings.HasPrefix(w, word) {
			return true
		}
	}
	return false
}
