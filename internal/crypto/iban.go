package crypto

import (
	"strings"
)

// ValidIBAN reports whether s (spaces and hyphens allowed) is a structurally valid IBAN
// with a correct ISO 7064 mod-97 check digit.
func ValidIBAN(s string) bool {
	n := NormalizeIBAN(s)
	if len(n) < 15 || len(n) > 34 {
		return false
	}
	for i, r := range n {
		switch {
		case i < 2 && (r < 'A' || r > 'Z'):
			return false
		case i >= 2 && i < 4 && (r < '0' || r > '9'):
			return false
		case !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9'):
			return false
		}
	}
	rearranged := n[4:] + n[:4]
	rem := 0
	for _, r := range rearranged {
		if r >= 'A' {
			v := int(r-'A') + 10
			rem = (rem*100 + v) % 97
		} else {
			rem = (rem*10 + int(r-'0')) % 97
		}
	}
	return rem == 1
}

// CardNumberSuffix returns the last four digits when s is a full payment card number
// (13-19 digits, spaces allowed, valid Luhn checksum), so callers can avoid storing it.
func CardNumberSuffix(s string) (string, bool) {
	d := strings.ReplaceAll(strings.TrimSpace(s), " ", "")
	if len(d) < 13 || len(d) > 19 {
		return "", false
	}
	sum := 0
	double := false
	for i := len(d) - 1; i >= 0; i-- {
		c := d[i]
		if c < '0' || c > '9' {
			return "", false
		}
		v := int(c - '0')
		if double {
			v *= 2
			if v > 9 {
				v -= 9
			}
		}
		sum += v
		double = !double
	}
	if sum%10 != 0 {
		return "", false
	}
	return d[len(d)-4:], true
}

// AccountLabelIdentity derives a safe display name and an IBAN from an account label that
// some exports fill with a raw identifier. A valid IBAN becomes the account's IBAN and the
// name its masked form; a full card number is reduced to its last four digits. Other labels
// are returned unchanged with an empty IBAN.
func AccountLabelIdentity(label string) (name, iban string) {
	if ValidIBAN(label) {
		return MaskIBAN(label), NormalizeIBAN(label)
	}
	if last4, ok := CardNumberSuffix(label); ok {
		return "Card **** " + last4, ""
	}
	return label, ""
}

// ExtractEmail returns the normalized lowercase e-mail address contained in s (either as a
// bare address or embedded in a label like "PayPal (user@example.com)"), or "" if none found.
func ExtractEmail(s string) string {
	for _, field := range strings.Fields(s) {
		cand := strings.Trim(field, "()<>[]{},;:\"'`")
		if isLikelyEmail(cand) {
			return strings.ToLower(cand)
		}
	}
	return ""
}

func isLikelyEmail(s string) bool {
	if len(s) < 5 || len(s) > 254 {
		return false
	}
	at := strings.IndexByte(s, '@')
	if at <= 0 || at != strings.LastIndexByte(s, '@') || at == len(s)-1 {
		return false
	}
	local := s[:at]
	domain := s[at+1:]
	if strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") || !strings.Contains(domain, ".") {
		return false
	}
	if strings.Contains(domain, "..") || strings.Contains(local, "..") {
		return false
	}
	for _, r := range s {
		if r <= ' ' || r == ',' || r == ';' {
			return false
		}
	}
	return true
}

// ExtractMaskedCardLast4 extracts the trailing 4 digits from a full or masked payment
// card label (e.g. "Card **** 0118", "434499xxxxxx2018", "Amazon Visa •••• 4242"),
// returning "" for IBANs, masked IBANs, UUIDs, or plain names.
func ExtractMaskedCardLast4(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return ""
	}
	if ValidIBAN(trimmed) || isMaskedIBANPrefix(trimmed) {
		return ""
	}
	if last4, ok := CardNumberSuffix(trimmed); ok {
		return last4
	}
	lower := strings.ToLower(trimmed)
	hasMask := strings.Contains(lower, "****") ||
		strings.Contains(lower, "xxxx") ||
		strings.Contains(trimmed, "••••") ||
		strings.Contains(trimmed, "••") ||
		strings.Contains(lower, "***")
	if !hasMask {
		return ""
	}
	// Reject strings that contain a masked IBAN token like "DE89 **** ...".
	for _, tok := range strings.Fields(trimmed) {
		if isMaskedIBANPrefix(tok) {
			return ""
		}
	}
	// Find the trailing 4 consecutive ASCII digits right at the end (ignoring trailing punctuation).
	cleaned := strings.TrimRight(trimmed, " )]}.,;:")
	if len(cleaned) < 4 {
		return ""
	}
	tail := cleaned[len(cleaned)-4:]
	for i := 0; i < 4; i++ {
		if tail[i] < '0' || tail[i] > '9' {
			return ""
		}
	}
	// Must not be part of a 5+ digit trailing number (e.g. a timestamp or zip code),
	// unless preceded by a mask character (x, *, •) or space/separator.
	if len(cleaned) > 4 {
		prev := cleaned[len(cleaned)-5]
		if prev >= '0' && prev <= '9' {
			return ""
		}
	}
	return tail
}

func isMaskedIBANPrefix(s string) bool {
	if len(s) < 4 {
		return false
	}
	return s[0] >= 'A' && s[0] <= 'Z' &&
		s[1] >= 'A' && s[1] <= 'Z' &&
		s[2] >= '0' && s[2] <= '9' &&
		s[3] >= '0' && s[3] <= '9'
}
