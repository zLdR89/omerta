package privacy

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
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

var merchantIndicators = []string{
	"gmbh", "ag", "kg", "ug", "se", "ohg", "gbr", "inc", "llc", "ltd", "corp", "co",
	"bank", "sparkasse", "volksbank", "rewe", "edeka", "aldi", "lidl", "dm", "rossmann",
	"amazon", "paypal", "spotify", "netflix", "apple", "google", "telekom", "vodafone",
	"o2", "db ", "bahn", "shell", "aral", "ikea", "zalando", "uber", "bolt", "hetzner",
	"cloudflare", "github", "openai", "anthropic", "versicherung", "allianz", "huk",
	"stadtwerke", "fiber", "stream", "coffee", "groceries", "market", "store", "shop",
	"employer", "plus", "energy", "telecom", "cloud",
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
	lower := strings.ToLower(cleaned)
	for _, ind := range merchantIndicators {
		if strings.Contains(lower, ind) {
			return cleaned
		}
	}
	// If the counterparty looks like a personal name (e.g., "Firstname Lastname" without business indicator),
	// replace it with a deterministic pseudonym so recurring clustering still works without leaking names.
	fields := strings.Fields(cleaned)
	if len(fields) >= 2 && len(fields) <= 4 {
		sum := sha256.Sum256([]byte("omerta:pii:cp:" + lower))
		return "PERSON_" + strings.ToUpper(hex.EncodeToString(sum[:4]))
	}
	return cleaned
}
