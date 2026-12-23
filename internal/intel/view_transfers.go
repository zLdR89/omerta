package intel

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/zLdR89/omerta/internal/domain"
)

// Matching of transfers between the sources of a combined view (Plan 18, ADR-0013). Nothing
// is stored: the same booking is spending in one workspace, income in the other and a
// transfer where both are shown.

// maxTransferGap is how far apart the two bookings of a transfer may be.
const maxTransferGap = 3 * 24 * time.Hour

// TransferSource is what is known about a source: the names it goes by (people, members) and
// the masked IBANs of its accounts.
type TransferSource struct {
	Names []string
	IBANs map[string]string // by account id
}

// Reasons why a pair counts as a transfer.
const (
	ReasonConfirmed = "confirmed"
	ReasonIBAN      = "iban"
	ReasonName      = "name"
	ReasonText      = "text"
)

// TransferPair is money leaving one source and arriving in another.
type TransferPair struct {
	Out, In domain.TransferSide
	Reason  string // empty for suggestions
}

// TransferMatch is the outcome for one view.
type TransferMatch struct {
	Matched     []TransferPair // netted out
	Suggestions []TransferPair // keep counting until the user confirms
	Rejected    []TransferPair // the user said no
}

// MatchTransfers pairs bookings of different sources: opposite amounts in the same currency,
// at most 3 days apart, and a second sign (the other account's IBAN, the other side's name
// or matching text). Without the second sign a pair is only suggested. Every booking pairs
// at most once; what the user decided goes first.
func MatchTransfers(sides []domain.TransferSide, sources map[string]TransferSource, decisions []domain.TransferDecision) TransferMatch {
	var out TransferMatch
	byID := make(map[string]domain.TransferSide, len(sides))
	for _, s := range sides {
		byID[s.ID] = s
	}
	used := map[string]bool{}
	rejected := map[[2]string]bool{}
	for _, d := range decisions {
		o, okOut := byID[d.OutID]
		i, okIn := byID[d.InID]
		if !okOut || !okIn || !CanBeTransfer(o, i) {
			continue
		}
		if !d.Confirmed {
			rejected[[2]string{d.OutID, d.InID}] = true
			out.Rejected = append(out.Rejected, TransferPair{Out: o, In: i})
		} else if !used[o.ID] && !used[i.ID] {
			used[o.ID], used[i.ID] = true, true
			out.Matched = append(out.Matched, TransferPair{Out: o, In: i, Reason: ReasonConfirmed})
		}
	}

	settled := settledWithin(sides)
	type amountKey struct {
		currency string
		minor    int64
	}
	incoming := map[amountKey][]domain.TransferSide{}
	for _, s := range sides {
		if s.AmountMinor > 0 && !used[s.ID] && !settled[s.ID] {
			k := amountKey{normCurrency(s.Currency), s.AmountMinor}
			incoming[k] = append(incoming[k], s)
		}
	}
	var sure, unsure []TransferPair
	for _, o := range sides {
		if o.AmountMinor >= 0 || used[o.ID] || settled[o.ID] {
			continue
		}
		for _, i := range incoming[amountKey{normCurrency(o.Currency), -o.AmountMinor}] {
			// Two flagged bookings need no help: neither counts anywhere.
			if o.SourceID == i.SourceID || o.Flagged && i.Flagged || gap(o, i) > maxTransferGap || rejected[[2]string{o.ID, i.ID}] {
				continue
			}
			p := TransferPair{Out: o, In: i, Reason: secondSign(o, i, sources)}
			if p.Reason != "" {
				sure = append(sure, p)
			} else {
				unsure = append(unsure, p)
			}
		}
	}
	strength := map[string]int{ReasonIBAN: 0, ReasonName: 1, ReasonText: 2}
	take := func(pairs []TransferPair) []TransferPair {
		slices.SortFunc(pairs, func(a, b TransferPair) int {
			return cmp.Or(cmp.Compare(strength[a.Reason], strength[b.Reason]), cmp.Compare(gap(a.Out, a.In), gap(b.Out, b.In)),
				a.Out.Date.Compare(b.Out.Date), cmp.Compare(a.Out.ID, b.Out.ID), cmp.Compare(a.In.ID, b.In.ID))
		})
		var taken []TransferPair
		for _, p := range pairs {
			if !used[p.Out.ID] && !used[p.In.ID] {
				used[p.Out.ID], used[p.In.ID] = true, true
				taken = append(taken, p)
			}
		}
		return taken
	}
	out.Matched = append(out.Matched, take(sure)...)
	out.Suggestions = take(unsure)
	for _, list := range [][]TransferPair{out.Matched, out.Suggestions, out.Rejected} {
		slices.SortStableFunc(list, func(a, b TransferPair) int { return b.Out.Date.Compare(a.Out.Date) })
	}
	return out
}

// CanBeTransfer reports bookings a user may confirm as one transfer: money out of one source
// and the same amount into another.
func CanBeTransfer(o, i domain.TransferSide) bool {
	return o.SourceID != i.SourceID && o.AmountMinor < 0 && o.AmountMinor == -i.AmountMinor && normCurrency(o.Currency) == normCurrency(i.Currency)
}

// settledWithin finds transfers whose two sides are in the same source. A flagged booking
// without its other side there may have it in another source.
func settledWithin(sides []domain.TransferSide) map[string]bool {
	type key struct {
		source, currency string
		minor            int64
	}
	open := map[key][]domain.TransferSide{}
	settled := map[string]bool{}
	for _, s := range sides {
		if !s.Flagged {
			continue
		}
		other := key{s.SourceID, normCurrency(s.Currency), -s.AmountMinor}
		best := -1
		for n, o := range open[other] {
			if o.AccountID != s.AccountID && gap(o, s) <= maxTransferGap && (best < 0 || gap(o, s) < gap(open[other][best], s)) {
				best = n
			}
		}
		if best >= 0 {
			settled[s.ID], settled[open[other][best].ID] = true, true
			open[other] = slices.Delete(open[other], best, best+1)
			continue
		}
		k := key{s.SourceID, normCurrency(s.Currency), s.AmountMinor}
		open[k] = append(open[k], s)
	}
	return settled
}

func gap(a, b domain.TransferSide) time.Duration { return a.Date.Sub(b.Date).Abs() }

func secondSign(o, i domain.TransferSide, sources map[string]TransferSource) string {
	from, to := sources[o.SourceID], sources[i.SourceID]
	switch {
	case sameIBAN(o.CounterpartyIBAN, to.IBANs[i.AccountID]), sameIBAN(i.CounterpartyIBAN, from.IBANs[o.AccountID]):
		return ReasonIBAN
	case namesOneOf(o.Counterparty, to.Names), namesOneOf(i.Counterparty, from.Names):
		return ReasonName
	case sameText(o.Text, i.Text):
		return ReasonText
	}
	return ""
}

// sameIBAN compares masked IBANs that still show country, check digits and the last four.
func sameIBAN(a, b string) bool {
	visible := 0
	for _, r := range a {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			visible++
		}
	}
	return visible >= 8 && a == b
}

// namesOneOf reports that text contains every word of one of the names, in any order
// ("Example, Alex").
func namesOneOf(text string, names []string) bool {
	have := words(text)
	for _, n := range names {
		need := words(n)
		if len(strings.Join(need, "")) >= 3 && subset(need, have) {
			return true
		}
	}
	return false
}

// genericWords say how money moved, not what for.
var genericWords = map[string]bool{
	"sepa": true, "ueberweisung": true, "dauerauftrag": true, "gutschrift": true, "lastschrift": true, "echtzeit": true,
	"online": true, "umbuchung": true, "uebertrag": true, "transfer": true, "payment": true, "standing": true, "order": true,
	"credit": true, "debit": true, "instant": true, "svwz": true, "eref": true, "notprovided": true, "zahlung": true, "bank": true,
}

// sameText reports the same purpose text: equal but for generic words, or one containing all
// words of a longer other.
func sameText(a, b string) bool {
	x, y := purpose(a), purpose(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	need := 8
	if len(x) == len(y) {
		need = 5
	}
	return len(strings.Join(x, "")) >= need && subset(x, y)
}

func purpose(s string) []string {
	return slices.DeleteFunc(words(s), func(w string) bool { return genericWords[w] })
}

func subset(need, have []string) bool {
	for _, w := range need {
		if !slices.Contains(have, w) {
			return false
		}
	}
	return len(need) > 0
}

var foldUmlauts = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss")

// words splits text into distinct lower-case words; banks write umlauts either way.
func words(s string) []string {
	list := strings.FieldsFunc(foldUmlauts.Replace(strings.ToLower(s)), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	slices.Sort(list)
	return slices.Compact(list)
}
