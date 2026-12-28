package privacy

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/zLdR89/omerta/internal/merchants"
)

// Names hides people known from the bookings in free text, in strict mode only. It works word by
// word, so a first name alone is found too. Names Omerta has never seen stay in the text.
type Names struct{ words map[string]bool }

// commonWords are also names or part of unknown shops' names; hiding them would spoil a question.
var commonWords = wordSet(`
	der die das den dem des ein eine einen einem einer eines und oder mit ohne von vom zum zur bei beim für fuer
	auf aus über ueber unter nach vor seit bis dass als wie viel viele was wer wen wem wann welche welcher welches
	wofür wofuer warum habe hab hat haben hatte war waren ist sind bin wird werden kann ich mein meine meinen meiner
	meinem mir mich wir uns unser unsere sie ihr ihre nicht kein keine noch schon mehr weniger alle alles insgesamt
	oft mal größte groesste höchste teuerste meisten letzte letzten letzter letztes dieser diese dieses diesen
	diesem heute gestern tag tage tagen woche wochen monat monate monaten monatlich jahr jahre jahren jährlich
	geld euro ausgegeben ausgaben ausgabe einnahmen einnahme bekommen erhalten gezahlt bezahlt überwiesen kosten
	kostet gekostet zahlungen zahlung buchung buchungen konto konten verträge vertrag abo abos budget kategorie
	händler läden laden geschäft pro gibt gebe gab zeig zeige
	januar februar märz maerz april mai juni juli august september oktober november dezember
	january february march may june july october december
	einkommen gehalt lohn wohnen miete nebenkosten strom gas wasser heizung lebensmittel einkauf restaurant
	restaurants essen gastronomie auto verkehr mobilität tanken bahn versicherung versicherungen telefon handy
	internet gesundheit arzt apotheke shopping kleidung steuer steuern gebühren umbuchung sparen freizeit reisen
	urlaub kinder haus garten
	the and for with from how much many did have has what which when where who last this that month months year
	years week day days spend spent spending income paid pay earn earned money all total most biggest largest
	account accounts contracts contract subscriptions subscription budget category merchant left
	housing utilities groceries dining transport insurance telecom health taxes fees transfer`)

var reWord = regexp.MustCompile(`[\pL\pM]+`)

var foldUmlauts = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss",
	"a\u0308", "ae", "o\u0308", "oe", "u\u0308", "ue") // also written as letter plus combining dots

// Fold makes spellings equal that banks and people mix: "MUELLER" and "Müller".
func Fold(s string) string { return foldUmlauts.Replace(strings.ToLower(s)) }

// NewNames collects the words of the given names. Names of companies belong left out.
func NewNames(names []string) *Names {
	n := &Names{words: map[string]bool{}}
	for _, name := range names {
		for _, w := range reWord.FindAllString(strings.ToLower(name), -1) {
			if len([]rune(w)) >= 3 && !commonWords[w] && !businessWords[w] {
				n.words[Fold(w)] = true
			}
		}
	}
	return n
}

// known returns the name behind a word, "Anna" for "Annas", or "".
func (n *Names) known(word string) string {
	lower := Fold(word)
	if n.words[lower] {
		return word
	}
	if n.words[strings.TrimSuffix(lower, "s")] {
		return word[:len(word)-1]
	}
	return ""
}

// Only reports whether a text is nothing but known names, such as a first name alone.
func (n *Names) Only(text string) bool {
	if n == nil || merchants.Match(text) != nil {
		return false
	}
	words := reWord.FindAllString(text, -1)
	for _, w := range words {
		if n.known(w) == "" {
			return false
		}
	}
	return len(words) > 0
}

// Hidden maps placeholders to what they stand for.
type Hidden map[string]string

// Hide replaces known names by PERSON_1, PERSON_2 and so on and notes them in hidden.
func (n *Names) Hide(mode Mode, text string, hidden Hidden) string {
	if n == nil || mode != ModeStrict {
		return text
	}
	var out strings.Builder
	last, name, end := 0, "", 0 // name: the run of known words that ends at end
	flush := func() {
		if name != "" {
			out.WriteString(hidden.placeholder(name))
			name, last = "", end
		}
	}
	for _, at := range reWord.FindAllStringIndex(text, -1) {
		found := n.known(text[at[0]:at[1]])
		if name != "" && found != "" && strings.Trim(text[end:at[0]], " -.") == "" {
			name, end = name+text[end:at[0]]+found, at[1]
			continue
		}
		flush()
		if found != "" {
			out.WriteString(text[last:at[0]])
			name, end = found, at[1]
		}
	}
	flush()
	return out.String() + text[last:]
}

func (h Hidden) placeholder(name string) string {
	for p, n := range h {
		if strings.EqualFold(n, name) {
			return p
		}
	}
	p := fmt.Sprintf("PERSON_%d", len(h)+1)
	h[p] = name
	return p
}

var rePlaceholder = regexp.MustCompile(`(?i)PERSON_\d+`)

// Restore puts the names back. ok is false if the text has a placeholder nobody hid.
func (h Hidden) Restore(text string) (restored string, ok bool) {
	ok = true
	restored = rePlaceholder.ReplaceAllStringFunc(text, func(p string) string {
		name, found := h[strings.ToUpper(p)]
		ok = ok && found
		return name
	})
	return restored, ok
}
