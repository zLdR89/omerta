// Package merchants recognises well-known merchants in booking counterparties and
// provides their logos without sending user data anywhere: brand marks come from an
// embedded subset of Simple Icons (CC0, see LICENSE-simple-icons.md), and for brands
// that Simple Icons lacks the server may fetch the brand's own website icon. Domains
// come only from the embedded catalog, never from bookings.
package merchants

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"unicode"
)

//go:embed catalog.json
var catalogJSON []byte

//go:embed icons.json
var iconsJSON []byte

// Merchant is a recognised brand.
type Merchant struct {
	Key    string // stable id, used in logo URLs
	Name   string
	Icon   string // Simple Icons slug, if the brand has a mark there
	Domain string // brand website, for the website icon when Icon is empty
	// Category is the default category of money spent there; empty for brands that sell all
	// kinds of things or only move money.
	Category string
	strict   bool
	tokens   [][]string
}

type catalogEntry struct {
	Name     string   `json:"name"`
	Aliases  []string `json:"aliases"`
	Icon     string   `json:"icon"`
	Domain   string   `json:"domain"`
	Category string   `json:"category"`
	Strict   bool     `json:"strict"`
}

type icon struct {
	Hex  string `json:"hex"`
	Path string `json:"path"`
}

var (
	loadOnce sync.Once
	all      []*Merchant
	byKey    map[string]*Merchant
	byFirst  map[string][]*Merchant
	icons    map[string]icon
)

func load() {
	loadOnce.Do(func() {
		var entries []catalogEntry
		if err := json.Unmarshal(catalogJSON, &entries); err != nil {
			panic(fmt.Sprintf("merchants: bad catalog: %v", err))
		}
		if err := json.Unmarshal(iconsJSON, &icons); err != nil {
			panic(fmt.Sprintf("merchants: bad icons: %v", err))
		}
		byKey = map[string]*Merchant{}
		byFirst = map[string][]*Merchant{}
		for _, e := range entries {
			m := &Merchant{Key: keyOf(e.Name), Name: e.Name, Icon: e.Icon, Domain: e.Domain, Category: e.Category, strict: e.Strict}
			for _, a := range e.Aliases {
				if t := tokenize(a); len(t) > 0 {
					m.tokens = append(m.tokens, t)
					byFirst[t[0]] = append(byFirst[t[0]], m)
				}
			}
			all = append(all, m)
			byKey[m.Key] = m
		}
	})
}

// All returns the catalog.
func All() []*Merchant {
	load()
	return all
}

// ByKey returns the merchant with the given key, or nil.
func ByKey(key string) *Merchant {
	load()
	return byKey[key]
}

func keyOf(name string) string {
	var b strings.Builder
	for _, r := range foldUmlauts(strings.ToLower(name)) {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func foldUmlauts(s string) string {
	return strings.NewReplacer("ä", "a", "ö", "o", "ü", "u", "ß", "ss", "é", "e", "è", "e").Replace(s)
}

// tokenize lower-cases, folds umlauts and splits on everything but letters and digits.
func tokenize(s string) []string {
	return strings.FieldsFunc(foldUmlauts(strings.ToLower(s)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// businessTokens may follow a strict alias ("OTTO GmbH & Co KG", "Penny Markt 1234"),
// anything else ("Otto Becker") means the alias is probably a person's name.
var businessTokens = map[string]bool{
	"gmbh": true, "co": true, "kg": true, "ag": true, "se": true, "ug": true, "ohg": true, "ek": true,
	"de": true, "com": true, "eu": true, "online": true, "shop": true, "store": true, "markt": true,
	"filiale": true, "versand": true, "deutschland": true, "germany": true, "services": true,
	"payments": true, "europe": true, "sarl": true, "sa": true, "sca": true, "ltd": true, "inc": true,
	"bv": true, "tankstelle": true, "station": true, "sagt": true, "danke": true, "bank": true,
}

// wrappers are payment services whose bookings often name the real merchant after them
// ("PAYPAL *NETFLIX"): the merchant behind them wins.
var wrappers = map[string]bool{"paypal": true, "klarna": true}

// IsPaymentService reports services that pay on behalf of other merchants.
func IsPaymentService(m *Merchant) bool { return m != nil && wrappers[m.Key] }

// Match returns the merchant a counterparty name refers to, or nil. The longest alias
// wins ("ebay kleinanzeigen" is Kleinanzeigen, not eBay).
func Match(counterparty string) *Merchant {
	load()
	toks := tokenize(counterparty)
	m, n := match(toks)
	if m != nil && wrappers[m.Key] && n < len(toks) {
		if inner, _ := match(toks[n:]); inner != nil {
			return inner
		}
	}
	return m
}

func match(toks []string) (*Merchant, int) {
	if len(toks) == 0 {
		return nil, 0
	}
	var best *Merchant
	bestLen := 0
	for _, m := range byFirst[toks[0]] {
		for _, alias := range m.tokens {
			if len(alias) <= bestLen || len(alias) > len(toks) || !hasPrefix(toks, alias) {
				continue
			}
			if m.strict && !onlyBusinessTokens(toks[len(alias):]) {
				continue
			}
			best, bestLen = m, len(alias)
		}
	}
	return best, bestLen
}

func hasPrefix(toks, alias []string) bool {
	for i, a := range alias {
		if toks[i] != a {
			return false
		}
	}
	return true
}

func onlyBusinessTokens(rest []string) bool {
	for _, t := range rest {
		if businessTokens[t] {
			continue
		}
		digits := true
		for _, r := range t {
			digits = digits && unicode.IsDigit(r)
		}
		if !digits {
			return false
		}
	}
	return true
}

// SVG renders the brand mark of a merchant with a Simple Icons entry in its brand colour.
func SVG(m *Merchant) ([]byte, bool) {
	load()
	if m == nil || m.Icon == "" {
		return nil, false
	}
	ic, ok := icons[m.Icon]
	if !ok {
		return nil, false
	}
	return []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="#` + ic.Hex + `" d="` + ic.Path + `"/></svg>`), true
}

// fetched holds the keys of merchants whose website icon is stored.
var fetched sync.Map

// SetFetched records that a website icon for key is stored (or no longer is).
func SetFetched(key string, ok bool) {
	if ok {
		fetched.Store(key, true)
	} else {
		fetched.Delete(key)
	}
}

// LogoURL returns the API path of the merchant's logo for a counterparty, or "".
func LogoURL(counterparty string) string {
	m := Match(counterparty)
	if m == nil {
		return ""
	}
	if m.Icon != "" {
		return "/api/v1/merchant-logos/" + m.Key + ".svg"
	}
	if _, ok := fetched.Load(m.Key); ok {
		return "/api/v1/merchant-logos/" + m.Key
	}
	return ""
}
