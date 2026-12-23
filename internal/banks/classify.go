package banks

import (
	"slices"
	"strings"
	"unicode"

	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/merchants"
)

// AccountFacts is what a source tells about an account, as input for its type.
type AccountFacts struct {
	ReportedType string // the connector's type; most banks report every account as "checking"
	BankName     string
	Product      string
	Name         string
	HasIBAN      bool
	// CurrencyPocket marks an account that shares its IBAN with one in another currency.
	// Such "pockets" hold everyday money in a foreign currency, not savings.
	CurrencyPocket bool
}

// walletKeys are payment services that hold a balance but are no bank account.
var walletKeys = []string{"paypal", "skrill", "neteller"}

// savingsParts mark a savings product anywhere in a word (German compounds);
// savingsWords only as a word of their own. productParts are too ambiguous for a label,
// which may be a person's name, but safe in the bank's product name ("PocketZINS").
var (
	savingsParts = []string{"tagesgeld", "festgeld", "sparkonto", "sparbuch", "sparbrief", "zinskonto", "extrakonto"}
	productParts = []string{"pocket"}
	savingsWords = map[string]bool{
		"pocket": true, "pockets": true, "vault": true, "savings": true, "saving": true, "sparen": true,
	}
)

// ClassifyAccount refines the reported account type with the bank, product and label. Only
// the generic types are refined; a specific one (savings, card, ...) stays as reported.
func ClassifyAccount(f AccountFacts) string {
	reported := strings.TrimSpace(f.ReportedType)
	switch reported {
	case "", "checking", "cash", "brokerage_cash":
		if isWallet(f.BankName) {
			return "wallet"
		}
	}
	if reported != "" && reported != "checking" {
		return reported
	}
	if !f.HasIBAN && crypto.ExtractMaskedCardLast4(f.Name) != "" {
		return "credit_card"
	}
	if !f.CurrencyPocket && (isSavingsLabel(f.Product, productParts...) || isSavingsLabel(f.Name)) {
		return "savings"
	}
	return "checking"
}

func isWallet(bankName string) bool {
	k := LogoKey(bankName)
	for _, w := range walletKeys {
		if strings.HasPrefix(k, w) {
			return true
		}
	}
	return false
}

func labelWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func isSavingsLabel(label string, extraParts ...string) bool {
	words := labelWords(label)
	for _, w := range words {
		if savingsWords[w] {
			return true
		}
	}
	joined := strings.Join(words, "")
	contains := func(p string) bool { return strings.Contains(joined, p) }
	return slices.ContainsFunc(savingsParts, contains) || slices.ContainsFunc(extraParts, contains)
}

// cardWords describe the kind of card in a product name, not its brand.
var cardWords = map[string]bool{
	"visa": true, "mastercard": true, "card": true, "karte": true, "kreditkarte": true, "credit": true,
	"debit": true, "gold": true, "platinum": true, "classic": true, "premium": true,
}

// CardBrand returns the catalog brand a card is co-branded with ("Amazon" for a card
// product "Amazon Visa"), or "" when the card carries only its bank's name or none.
func CardBrand(accountType, bankName, product, name string) string {
	if accountType != "card" && accountType != "credit_card" {
		return ""
	}
	label := product
	if strings.TrimSpace(label) == "" {
		label = name
	}
	var words []string
	for _, w := range labelWords(label) {
		if !cardWords[w] {
			words = append(words, w)
		}
	}
	m := merchants.Match(strings.Join(words, " "))
	if m == nil {
		return ""
	}
	if own := merchants.Match(bankName); own == m || strings.HasPrefix(LogoKey(bankName), LogoKey(m.Name)) {
		return ""
	}
	return m.Name
}
