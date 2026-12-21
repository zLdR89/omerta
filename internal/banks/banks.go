// Package banks derives a human-readable bank name for an account from data Omerta
// already has (an IBAN, an import label), without any network lookup.
package banks

import (
	"strings"
)

// knownBLZ maps German bank codes (BLZ) of widely used direct banks and central
// institutes to a short display name. Branch-level codes of regional banks are
// covered by the network digit fallback in NameForIBAN.
var knownBLZ = map[string]string{
	"50010517": "ING",
	"12030000": "DKB",
	"20041111": "comdirect",
	"20041133": "comdirect",
	"20041144": "comdirect",
	"20041155": "comdirect",
	"20041166": "comdirect",
	"20041177": "comdirect",
	"20041188": "comdirect",
	"20041199": "comdirect",
	"10012345": "Trade Republic",
	"11010100": "Solaris",
	"10017997": "Holvi",
	"76030080": "Consorsbank",
	"10010010": "Postbank",
	"10011001": "N26",
	"50024024": "C24",
	"43060967": "GLS Bank",
	"10077777": "norisbank",
	"50070010": "Deutsche Bank",
	"50040000": "Commerzbank",
}

// NameForIBAN returns a bank name for a German IBAN: an exact BLZ match first, then
// the bank group encoded in the BLZ's fourth digit (Netzkennziffer). It returns ""
// for non-German or invalid input. Callers must pass the full IBAN, so it only runs
// where the IBAN is still known (sync and import), never on masked values.
func NameForIBAN(iban string) string {
	n := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(iban), " ", ""), "-", ""))
	if len(n) != 22 || !strings.HasPrefix(n, "DE") {
		return ""
	}
	blz := n[4:12]
	for _, r := range blz {
		if r < '0' || r > '9' {
			return ""
		}
	}
	if name, ok := knownBLZ[blz]; ok {
		return name
	}
	switch blz[3] {
	case '5':
		return "Sparkasse"
	case '6', '9':
		return "Volksbank Raiffeisenbank"
	case '4':
		return "Commerzbank"
	case '7':
		return "Deutsche Bank"
	}
	return ""
}

// NameForLabel recognises payment services and co-branded card labels that exports
// identify without a German IBAN (e.g. PayPal e-mail addresses, Amazon Visa / Openbank Pay).
func NameForLabel(label string) string {
	l := strings.TrimSpace(label)
	at := strings.Index(l, "@")
	if at > 0 && at < len(l)-3 && !strings.ContainsAny(l, " \t") && strings.Contains(l[at:], ".") {
		return "PayPal"
	}
	lower := strings.ToLower(l)
	if strings.Contains(lower, "amazon visa") || strings.Contains(lower, "openbank pay") || strings.Contains(lower, "openbankpay") || strings.Contains(lower, "zinia") {
		return "Openbank Pay"
	}
	return ""
}
