package privacy

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/merchants"
)

// Mode defines outbound PII redaction policy for AI providers and MCP clients.
type Mode string

const (
	ModeDisabled Mode = "disabled"
	ModeStrict   Mode = "strict"
	ModeBalanced Mode = "balanced"
	ModeFull     Mode = "full"
)

// ErrAIDisabled is returned when outbound AI processing is requested while mode is "disabled".
var ErrAIDisabled = errors.New("outbound AI processing is disabled by privacy configuration")

var (
	// Matches compact or 4-char grouped IBANs without greedily consuming trailing words like "BIC"
	reIBAN = regexp.MustCompile(`\b[A-Z]{2}[0-9]{2}(?:[A-Z0-9]{11,30}|(?: [A-Z0-9]{4}){2,7}(?: [A-Z0-9]{1,4})?)\b`)
	// Matches labeled BIC/SWIFT codes as well as standalone 8 or 11-char uppercase BICs (e.g. COBADEFFXXX)
	reBIC = regexp.MustCompile(`\b(?:(?:BIC|SWIFT)\s*[:=]?\s*)?[A-Z]{4}(?:DE|AT|CH|NL|LT|IE|FR|ES|IT|BE|FI|GB|LU|PL|SE|DK|NO|CZ)[A-Z0-9]{2}(?:[A-Z0-9]{3})?\b`)
	// Matches email addresses
	reEmail = regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`)
	// Matches phone numbers
	rePhone = regexp.MustCompile(`(?:\+|00)[0-9][0-9\s\-/()]{6,18}[0-9]`)
	// Matches long digit sequences (account numbers, customer IDs, card numbers >= 8 digits)
	reLongDigits = regexp.MustCompile(`\b[0-9]{8,20}\b`)
	// Matches common EU/German & English street addresses (e.g. "Musterstraße 12a, 10115 Berlin" or "123 Main Street")
	reStreetEU = regexp.MustCompile(`(?i)\b[A-Za-zÄÖÜäöüß\-]+(?:straße|strasse|str\.|weg|allee|platz|gasse|ring|damm)\s+[0-9]+[a-zA-Z]?(?:[,\s]+[0-9]{4,5}\s+[A-Za-zÄÖÜäöüß\-]+)?`)
	reStreetEN = regexp.MustCompile(`(?i)\b[0-9]{1,5}\s+[A-Za-z]+\s+(?:Street|St\.?|Avenue|Ave\.?|Road|Rd\.?|Boulevard|Blvd\.?|Lane|Ln\.?)\b`)
)

// businessWords mark a company when they stand alone, businessParts also inside a word
// ("Stadtapotheke"). Short ones must stand alone: "co" is part of Nicole, "ag" of Agnes.
var businessWords = wordSet(`gmbh mbh ag kg kgaa ug se ohg gbr ev eg inc llc ltd corp co sarl bv sa spa
	bank db ihk aok tuv vhs kfz bar cafe pub grill pizza sushi kiosk hotel hostel markt market shop store
	kino club verein studio fitness gym taxi parken parking bahn bus airlines air energy energie strom
	telecom mobile cloud online media software systems digital services service coffee groceries fiber
	stream employer plus casa stadt gemeinde amt finanzamt landkreis museum theater zoo tankstelle`)

var businessParts = []string{
	"sparkasse", "volksbank", "raiffeisen", "versicherung", "krankenkasse", "stadtwerke", "apotheke",
	"restaurant", "ristorante", "trattoria", "pizzeria", "bäckerei", "baeckerei", "metzgerei", "gaststätte",
	"gasthof", "brauerei", "supermarkt", "baumarkt", "getränke", "drogerie", "parkhaus", "tankstelle",
	"werkstatt", "autohaus", "verkehrsbetriebe", "hausverwaltung", "immobilien", "finanzamt", "bundes",
	"universität", "hochschule", "krankenhaus", "klinik", "marketplace", "solutions", "technolog", "payments",
	"international", "deutschland",
}

func wordSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(s) {
		out[w] = true
	}
	return out
}

var reDomain = regexp.MustCompile(`(?i)\b[a-z0-9\-]{2,}\.(?:de|com|net|org|eu|io|at|ch|shop|app)\b`)

// PossiblePerson reports whether a counterparty may be a private person: at least two words and
// nothing that marks a business. Unknown shops are reported too; that is the safe side.
func PossiblePerson(name string) bool {
	if merchants.Match(name) != nil || strings.Contains(name, "*") || reDomain.MatchString(name) {
		return false
	}
	lower := strings.ToLower(name)
	words := strings.FieldsFunc(strings.NewReplacer("e.v.", "ev", "e. v.", "ev", "e.g.", "eg").Replace(lower), func(r rune) bool {
		return !unicode.IsLetter(r)
	})
	n := 0
	for _, w := range words {
		if businessWords[w] {
			return false
		}
		if len([]rune(w)) > 1 {
			n++
		}
	}
	for _, p := range businessParts {
		if strings.Contains(lower, p) {
			return false
		}
	}
	return n >= 2
}

// ParseMode parses and validates a PII redaction mode string.
func ParseMode(raw string) (Mode, error) {
	switch Mode(strings.ToLower(strings.TrimSpace(raw))) {
	case "", ModeStrict:
		return ModeStrict, nil
	case ModeDisabled:
		return ModeDisabled, nil
	case ModeBalanced:
		return ModeBalanced, nil
	case ModeFull:
		return ModeFull, nil
	default:
		return "", errors.New("invalid PII redaction mode")
	}
}

// RedactedAccount is the privacy-filtered account representation safe for MCP/LLM consumption.
type RedactedAccount struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	AccountType  string `json:"account_type"`
	Currency     string `json:"currency"`
	BalanceMinor int64  `json:"balance_minor"`
	IBANMasked   string `json:"iban_masked,omitempty"` // omitted in strict mode
}

// RedactedTransaction is the privacy-filtered transaction representation safe for MCP/LLM consumption.
type RedactedTransaction struct {
	ID                  string    `json:"id"`
	AccountID           string    `json:"account_id"`
	BookingDate         time.Time `json:"booking_date"`
	AmountMinor         int64     `json:"amount_minor"`
	Currency            string    `json:"currency"`
	CounterpartyLabel   string    `json:"counterparty_label"`
	CategoryName        string    `json:"category_name,omitempty"`
	RemittanceSanitized string    `json:"remittance_sanitized,omitempty"`
	Status              string    `json:"status"`
	IsInternalTransfer  bool      `json:"is_internal_transfer"`
}

// RedactAccount applies the specified PII redaction mode to an Account.
func RedactAccount(mode Mode, a domain.Account) RedactedAccount {
	out := RedactedAccount{
		ID:           a.ID,
		Name:         SanitizeText(mode, a.Name),
		AccountType:  a.AccountType,
		Currency:     a.Currency,
		BalanceMinor: a.BalanceMinor,
	}
	if mode == ModeFull {
		out.IBANMasked = a.IBANMasked
	}
	return out
}

// RedactTransaction applies the specified PII redaction mode to a Transaction.
func RedactTransaction(mode Mode, tx domain.Transaction, categoryName string) RedactedTransaction {
	cp := tx.CounterpartyName
	switch mode {
	case ModeStrict:
		cp = sanitizeCounterpartyStrict(cp)
	case ModeBalanced:
		cp = SanitizeText(ModeBalanced, cp)
	case ModeFull:
		// Full context allowed for local/LAN endpoints (still never exposes raw encrypted payload).
	default:
		cp = sanitizeCounterpartyStrict(cp)
	}

	return RedactedTransaction{
		ID:                  tx.ID,
		AccountID:           tx.AccountID,
		BookingDate:         tx.BookingDate,
		AmountMinor:         tx.AmountMinor,
		Currency:            tx.Currency,
		CounterpartyLabel:   cp,
		CategoryName:        categoryName,
		RemittanceSanitized: SanitizeText(mode, tx.RemittanceInfo),
		Status:              tx.Status,
		IsInternalTransfer:  tx.IsInternalTransfer,
	}
}

// SanitizeText scrubs IBANs, BICs, emails, phones, street addresses, and long account numbers.
func SanitizeText(mode Mode, text string) string {
	if text == "" || mode == ModeFull {
		return text
	}
	s := reIBAN.ReplaceAllString(text, "[REDACTED_IBAN]")
	s = reBIC.ReplaceAllString(s, "[REDACTED_BIC]")
	s = reEmail.ReplaceAllString(s, "[REDACTED_EMAIL]")
	s = rePhone.ReplaceAllString(s, "[REDACTED_PHONE]")
	s = reStreetEU.ReplaceAllString(s, "[REDACTED_ADDRESS]")
	s = reStreetEN.ReplaceAllString(s, "[REDACTED_ADDRESS]")
	s = reLongDigits.ReplaceAllString(s, "[REDACTED_ID]")
	return strings.TrimSpace(s)
}

func sanitizeCounterpartyStrict(name string) string {
	cleaned := SanitizeText(ModeStrict, name)
	if cleaned == "" {
		return ""
	}
	// A deterministic pseudonym, so recurring bookings still belong together.
	if PossiblePerson(cleaned) {
		sum := sha256.Sum256([]byte("omerta:pii:cp:" + strings.ToLower(cleaned)))
		return "PERSON_" + strings.ToUpper(hex.EncodeToString(sum[:4]))
	}
	return cleaned
}
