package intel

import (
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

func TestMatchTransfers(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC) }
	known := map[string]TransferSource{
		"alex": {Names: []string{"Alex Example"}, IBANs: map[string]string{"a-giro": "DE89 **** **** **** 3000"}},
		"home": {Names: []string{"Alex Example", "Sam"}, IBANs: map[string]string{"h-joint": "DE02 **** **** **** 1111"}},
		"biz":  {Names: []string{"Nordic Studio"}},
	}
	side := func(id, source, account string, d int, amount int64) domain.TransferSide {
		return domain.TransferSide{ID: id, SourceID: source, AccountID: account, Date: day(d), AmountMinor: amount, Currency: "EUR"}
	}
	with := func(s domain.TransferSide, who, text string) domain.TransferSide {
		s.Counterparty, s.Text = who, text
		return s
	}
	flagged := func(s domain.TransferSide) domain.TransferSide { s.Flagged = true; return s }
	chf := func(s domain.TransferSide) domain.TransferSide { s.Currency = "CHF"; return s }
	iban := func(s domain.TransferSide, v string) domain.TransferSide { s.CounterpartyIBAN = v; return s }

	for name, c := range map[string]struct {
		sides             []domain.TransferSide
		decisions         []domain.TransferDecision
		matched, suggests []string // "out>in:reason"
	}{
		"name of the other side": {
			sides:   []domain.TransferSide{with(side("o", "alex", "a-giro", 3, -50000), "Sam and Alex", "x"), with(side("i", "home", "h-joint", 4, 50000), "EXAMPLE, ALEX", "y")},
			matched: []string{"o>i:name"},
		},
		"iban of the other account": {
			sides:   []domain.TransferSide{iban(side("o", "alex", "a-giro", 3, -50000), "DE02 **** **** **** 1111"), side("i", "home", "h-joint", 3, 50000)},
			matched: []string{"o>i:iban"},
		},
		"same purpose": {
			sides:   []domain.TransferSide{with(side("o", "alex", "a-giro", 3, -50000), "", "SEPA Überweisung Haushaltsgeld"), with(side("i", "home", "h-joint", 3, 50000), "", "haushaltsgeld")},
			matched: []string{"o>i:text"},
		},
		"generic words are no sign": {
			sides:    []domain.TransferSide{with(side("o", "alex", "a-giro", 3, -50000), "Shop", "SEPA Überweisung"), with(side("i", "home", "h-joint", 3, 50000), "Employer", "SEPA Ueberweisung")},
			suggests: []string{"o>i:"},
		},
		"equal amounts alone only suggest": {
			sides:    []domain.TransferSide{with(side("o", "alex", "a-giro", 3, -999), "Shop", "order 1"), with(side("i", "home", "h-joint", 3, 999), "Refund", "case 2")},
			suggests: []string{"o>i:"},
		},
		"too far apart, other currency, same source, same direction": {
			sides: []domain.TransferSide{
				with(side("o", "alex", "a-giro", 1, -100), "Sam", "x"), side("late", "home", "h-joint", 5, 100),
				chf(side("chf", "home", "h-joint", 1, 100)), side("same", "alex", "a-2", 1, 100), side("dir", "home", "h-joint", 1, -200), side("dir2", "alex", "a-giro", 1, -200),
			},
		},
		"each booking pairs once, nearest first": {
			sides: []domain.TransferSide{
				with(side("o1", "alex", "a-giro", 3, -100), "Sam", ""), with(side("o2", "alex", "a-giro", 5, -100), "Sam", ""),
				side("i", "home", "h-joint", 5, 100),
			},
			matched: []string{"o2>i:name"},
		},
		"a second sign beats a nearer date": {
			sides: []domain.TransferSide{
				with(side("shop", "alex", "a-giro", 5, -100), "Shop", ""), with(side("o", "alex", "a-giro", 3, -100), "Sam", ""),
				side("i", "home", "h-joint", 5, 100),
			},
			matched: []string{"o>i:name"},
		},
		"a transfer inside its workspace stays there": {
			sides: []domain.TransferSide{
				flagged(with(side("o", "alex", "a-giro", 3, -100), "Alex Example", "")), flagged(side("o2", "alex", "a-2", 3, 100)),
				with(side("i", "home", "h-joint", 3, 100), "Alex Example", ""),
			},
		},
		"flagged on one side with its other half elsewhere": {
			sides:   []domain.TransferSide{flagged(with(side("o", "alex", "a-giro", 3, -100), "Sam", "")), side("i", "home", "h-joint", 3, 100)},
			matched: []string{"o>i:name"},
		},
		"confirmed counts without a sign": {
			sides:     []domain.TransferSide{side("o", "alex", "a-giro", 3, -100), side("i", "home", "h-joint", 3, 100)},
			decisions: []domain.TransferDecision{{OutID: "o", InID: "i", Confirmed: true}},
			matched:   []string{"o>i:confirmed"},
		},
		"rejected stays rejected, the booking may pair elsewhere": {
			sides:     []domain.TransferSide{with(side("o", "alex", "a-giro", 3, -100), "Sam Nordic Studio", ""), side("i", "home", "h-joint", 3, 100), side("b", "biz", "b", 4, 100)},
			decisions: []domain.TransferDecision{{OutID: "o", InID: "i"}},
			matched:   []string{"o>b:name"},
		},
		"decisions about bookings out of sight do nothing": {
			sides:     []domain.TransferSide{side("o", "alex", "a-giro", 3, -100)},
			decisions: []domain.TransferDecision{{OutID: "o", InID: "gone", Confirmed: true}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := MatchTransfers(c.sides, known, c.decisions)
			check := func(what string, pairs []TransferPair, want []string) {
				var have []string
				for _, p := range pairs {
					have = append(have, p.Out.ID+">"+p.In.ID+":"+p.Reason)
				}
				if len(have) != len(want) || len(have) > 0 && have[0] != want[0] {
					t.Errorf("%s = %v, want %v", what, have, want)
				}
			}
			check("matched", got.Matched, c.matched)
			check("suggestions", got.Suggestions, c.suggests)
		})
	}
}
