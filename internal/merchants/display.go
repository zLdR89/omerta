package merchants

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	// Card terminals and shop systems put their own name first: "SumUp  *CAFE XY".
	terminalPrefix = regexp.MustCompile(`(?i)^(sumup|zettle|izettle|iz|sq|tst|pp|paypal|lsp|ppro|nyx|stripe|mollie|adyen)\s*[*_]\s*`)
	// "EDEKA MUELLER//BERLIN/DE": the place follows the name.
	placeSuffix = regexp.MustCompile(`\s*//.*$`)
	thanks      = regexp.MustCompile(`(?i)\s+sagt\s+danke\b.*$`)
	// A branch or reference number at the end, with an optional word for it.
	numberSuffix = regexp.MustCompile(`(?i)[\s,;.#-]+((fil(iale)?|markt|store|nr|ref|id)\.?\s*)?#?\d[\d./-]*$`)
	spaces       = regexp.MustCompile(`\s+`)
)

// Words that keep their own spelling when a shouted name is written normally.
var spelling = map[string]string{
	"gmbh": "GmbH", "mbh": "mbH", "ag": "AG", "kg": "KG", "kgaa": "KGaA", "ug": "UG", "ohg": "OHG", "se": "SE", "ek": "eK",
	"ev": "eV", "eg": "eG", "co": "Co", "sa": "SA", "bv": "BV", "nv": "NV", "inc": "Inc", "ltd": "Ltd", "llc": "LLC",
	"und": "und", "der": "der", "die": "die", "das": "das", "am": "am", "im": "im", "an": "an", "von": "von", "zu": "zu",
	"zur": "zur", "zum": "zum", "and": "and", "of": "of", "the": "the",
}

// DisplayName is the readable name of a counterparty: the bank's text without terminal
// prefixes, places and branch numbers, and not in capitals. If that text belongs to a brand of
// the catalog, it is the brand's name. It is empty when there is nothing to improve ("Amazon
// Prime" stays). The bank's text itself is never changed.
func DisplayName(counterparty string) string {
	original := strings.TrimSpace(counterparty)
	name := clean(original)
	if m := Match(original); m != nil && !IsPaymentService(m) && (name != original || strings.ContainsAny(original, "*0123456789")) {
		name = m.Name
	}
	if name == original || len([]rune(name)) < 3 || !hasLetters(name) {
		return ""
	}
	return name
}

func clean(s string) string {
	s = terminalPrefix.ReplaceAllString(s, "")
	s = placeSuffix.ReplaceAllString(s, "")
	s = thanks.ReplaceAllString(s, "")
	for {
		next := numberSuffix.ReplaceAllString(s, "")
		if next == s || !hasLetters(next) {
			break
		}
		s = next
	}
	s = strings.TrimSpace(spaces.ReplaceAllString(s, " "))
	if shouted(s) {
		s = unshout(s)
	}
	return s
}

func hasLetters(s string) bool { return strings.IndexFunc(s, unicode.IsLetter) >= 0 }

// shouted reports names in capitals. Short ones ("DM", "ADAC") are usually spelled that way.
func shouted(s string) bool {
	letters := 0
	for _, r := range s {
		if unicode.IsLower(r) {
			return false
		}
		if unicode.IsLetter(r) {
			letters++
		}
	}
	return letters > 5 || strings.Contains(s, " ") && letters > 3
}

func unshout(s string) string {
	words := strings.Split(s, " ")
	for i, w := range words {
		low := strings.ToLower(w)
		if own, ok := spelling[strings.ReplaceAll(strings.Trim(low, "."), ".", "")]; ok && i > 0 {
			words[i] = own
			continue
		}
		if len([]rune(w)) <= 2 || !strings.ContainsAny(low, "aeiouyäöü") {
			continue // an abbreviation: "DB", "HKK"
		}
		start := true
		words[i] = strings.Map(func(r rune) rune {
			out := r
			if !start {
				out = unicode.ToLower(r)
			}
			start = !unicode.IsLetter(r) && r != '\''
			return out
		}, w)
	}
	return strings.Join(words, " ")
}
