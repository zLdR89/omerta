package store

import (
	"sort"
	"strings"
	"unicode"

	"github.com/zLdR89/omerta/internal/domain"
)

// Duplicate detection across sources of one real account.
//
// Sources are batches: one live connection, or one import run. Rows of one batch are never
// duplicates of each other (two equal coffees on one day are two coffees). Batches are
// processed by authority: live sources first, then imports by age. Every row of a later
// batch may match at most one row of the earlier batches, and every earlier row absorbs at
// most one row per later batch. A match needs the same currency and amount and booking
// dates at most three days apart; similar text decides between candidates. Same amount and
// date with clearly different text marks a suspect, which stays visible until the user
// decides. Decisions of the user ("confirmed", "kept") are never recomputed.

const (
	dupMaxDays     = 3
	suspectMaxDays = 1
)

// dupRow is one booking as the matcher sees it.
type dupRow struct {
	ID     string
	Batch  string
	Day    int // days since the Unix epoch
	Amount int64
	Cur    string
	CP     string
	Rem    string
	State  string
	DupOf  string
}

// dupDecision is the duplicate mark a row should carry.
type dupDecision struct {
	DupOf string
	State string
}

// matchDuplicates returns the mark of every row (an empty decision means visible and not a
// duplicate). batchOrder lists the batches by authority, most trusted first; batches not
// listed follow in name order.
func matchDuplicates(rows []dupRow, batchOrder []string) map[string]dupDecision {
	out := make(map[string]dupDecision, len(rows))
	rank := make(map[string]int, len(batchOrder))
	for i, b := range batchOrder {
		rank[b] = i
	}
	byBatch := map[string][]int{}
	var batches []string
	for i, r := range rows {
		if _, ok := byBatch[r.Batch]; !ok {
			batches = append(batches, r.Batch)
		}
		byBatch[r.Batch] = append(byBatch[r.Batch], i)
	}
	sort.SliceStable(batches, func(i, j int) bool {
		ri, iok := rank[batches[i]]
		rj, jok := rank[batches[j]]
		switch {
		case iok && jok:
			return ri < rj
		case iok != jok:
			return iok
		}
		return batches[i] < batches[j]
	})

	type poolEntry struct {
		row  int
		used map[string]bool // batches that already matched this row
	}
	pool := map[string][]*poolEntry{} // currency|amount -> earlier rows
	key := func(r dupRow) string { return strings.ToUpper(r.Cur) + "|" + itoa64(r.Amount) }
	byID := make(map[string]int, len(rows))
	for i, r := range rows {
		byID[r.ID] = i
	}
	entryOf := map[int]*poolEntry{}

	for _, b := range batches {
		idx := byBatch[b]
		sort.SliceStable(idx, func(i, j int) bool {
			if rows[idx[i]].Day != rows[idx[j]].Day {
				return rows[idx[i]].Day < rows[idx[j]].Day
			}
			return rows[idx[i]].ID < rows[idx[j]].ID
		})
		decided := map[int]bool{}
		// User decisions first: confirmed duplicates keep their target, kept rows stay.
		for _, i := range idx {
			r := rows[i]
			switch r.State {
			case domain.DuplicateConfirmed:
				if r.DupOf != "" {
					out[r.ID] = dupDecision{DupOf: r.DupOf, State: domain.DuplicateConfirmed}
					if t, ok := byID[r.DupOf]; ok {
						if e := entryOf[t]; e != nil {
							e.used[b] = true
						}
					}
				}
				decided[i] = true
			case domain.DuplicateKept:
				out[r.ID] = dupDecision{State: domain.DuplicateKept}
				decided[i] = true
			}
		}
		passes := []struct {
			maxDays    int
			compatible bool
		}{{0, true}, {dupMaxDays, true}, {suspectMaxDays, false}}
		for _, p := range passes {
			for _, i := range idx {
				if decided[i] {
					continue
				}
				r := rows[i]
				var best *poolEntry
				bestDist := 1 << 30
				for _, e := range pool[key(r)] {
					c := rows[e.row]
					if e.used[b] || c.Batch == b {
						continue
					}
					d := absInt(c.Day - r.Day)
					if d > p.maxDays {
						continue
					}
					if textsCompatible(r.CP, r.Rem, c.CP, c.Rem) != p.compatible {
						continue
					}
					if d < bestDist {
						best, bestDist = e, d
					}
				}
				if best == nil {
					continue
				}
				best.used[b] = true
				decided[i] = true
				state := domain.DuplicateAuto
				if !p.compatible {
					state = domain.DuplicateSuspect
				}
				out[r.ID] = dupDecision{DupOf: rows[best.row].ID, State: state}
			}
		}
		// Rows of this batch that are no duplicate become candidates for later batches.
		for _, i := range idx {
			d, has := out[rows[i].ID]
			if has && d.DupOf != "" {
				continue
			}
			e := &poolEntry{row: i, used: map[string]bool{}}
			entryOf[i] = e
			pool[key(rows[i])] = append(pool[key(rows[i])], e)
		}
	}
	return out
}

// textsCompatible reports whether two bookings may describe the same payment. Missing text
// on either side never argues against a match.
func textsCompatible(aCP, aRem, bCP, bRem string) bool {
	ta := matchTokens(aCP + " " + aRem)
	tb := matchTokens(bCP + " " + bRem)
	if len(ta) == 0 || len(tb) == 0 {
		return true
	}
	ca, cb := normalizeMergeText(aCP), normalizeMergeText(bCP)
	if ca != "" && cb != "" && counterpartiesCompatible(ca, cb) {
		return true
	}
	for t := range ta {
		if tb[t] {
			return true
		}
	}
	fa, fb := compactText(aCP+aRem), compactText(bCP+bRem)
	if pa := compactText(aCP); len(pa) >= 4 && strings.Contains(fb, pa) {
		return true
	}
	if pb := compactText(bCP); len(pb) >= 4 && strings.Contains(fa, pb) {
		return true
	}
	return false
}

// matchStopwords are booking words that say nothing about who was paid.
var matchStopwords = map[string]bool{
	"sepa": true, "lastschrift": true, "gutschrift": true, "überweisung": true, "ueberweisung": true,
	"dauerauftrag": true, "kartenzahlung": true, "karte": true, "zahlung": true, "debit": true,
	"card": true, "payment": true, "gmbh": true, "und": true, "der": true, "die": true, "das": true,
	"für": true, "fuer": true, "from": true, "the": true, "with": true, "ihr": true, "ihre": true,
	"einkauf": true, "bei": true, "end": true, "ref": true, "mref": true, "cred": true, "eref": true,
	"svwz": true, "abwa": true, "kref": true, "visa": true, "mastercard": true, "girocard": true,
	"euro": true, "eur": true, "datum": true, "uhr": true, "folgenummer": true, "verfall": true,
	"online": true, "www": true, "com": true, "bank": true, "sagt": true, "danke": true,
	"notprovided": true, "kunde": true, "kundennr": true, "rechnung": true, "monat": true,
}

func matchTokens(s string) map[string]bool {
	out := map[string]bool{}
	for _, f := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		digits := strings.IndexFunc(f, func(r rune) bool { return !unicode.IsDigit(r) }) < 0
		if matchStopwords[f] || (digits && len(f) < 6) || (!digits && len([]rune(f)) < 4) {
			continue
		}
		out[f] = true
	}
	return out
}

func compactText(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func itoa64(v int64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [24]byte
	i := len(buf)
	for {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
		if v == 0 {
			break
		}
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
