package intel

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/zLdR89/omerta/internal/ai"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/merchants"
	"github.com/zLdR89/omerta/internal/privacy"
	"github.com/zLdR89/omerta/internal/store"
)

// ErrNoAnswer means the question is nothing Omerta can compute.
var ErrNoAnswer = errors.New("no answer from the bookings")

// Answer is computed from the bookings alone. It repeats the query it answers, so a person can
// see what a question was understood as.
type Answer struct {
	Query  ai.Query     `json:"query"`
	From   *time.Time   `json:"from,omitempty"`
	To     *time.Time   `json:"to,omitempty"` // exclusive
	Totals []AnswerLine `json:"totals"`       // one per currency
	Groups []AnswerLine `json:"groups,omitempty"`
	// Bookings behind the totals, newest first, at most maxAnswerBookings of BookingCount.
	Bookings     []AnswerBooking `json:"bookings,omitempty"`
	BookingCount int             `json:"booking_count"`
}

const maxAnswerBookings = 50

// AnswerBooking is a booking that counts towards an answer.
type AnswerBooking struct {
	ID          string    `json:"id"`
	Date        time.Time `json:"date"`
	Name        string    `json:"name"`
	AmountMinor int64     `json:"amount_minor"` // signed
	Currency    string    `json:"currency"`
}

// AnswerLine is an amount with the number of bookings (or contracts, accounts) behind it.
type AnswerLine struct {
	Label         string `json:"label,omitempty"`
	Currency      string `json:"currency"`
	AmountMinor   int64  `json:"amount_minor"`
	Count         int    `json:"count"`
	TransactionID string `json:"transaction_id,omitempty"`
}

// AnswerQuery computes a query for a workspace.
func AnswerQuery(ctx context.Context, st *store.Store, workspaceID string, q ai.Query, now time.Time) (*Answer, error) {
	from, to, ok := queryRange(q.Period, now)
	if !ok {
		return nil, ErrNoAnswer
	}
	out := &Answer{Query: q, From: from, To: to}
	sums := newLines()
	switch q.Kind {
	case "balance":
		accts, err := st.ListAccounts(ctx, workspaceID)
		if err != nil {
			return nil, err
		}
		for _, a := range accts {
			sums.add("", a.Currency, a.BalanceMinor)
		}
	case "contracts":
		list, err := st.ListContracts(ctx, workspaceID)
		if err != nil {
			return nil, err
		}
		groups := newLines()
		for _, c := range list {
			if c.Kind == domain.ContractKindIncome || !ContractCounts(c, now) || !sameMerchant(c.ProviderName, q.Merchant) {
				continue
			}
			sums.add("", c.Currency, MonthlyMinor(c))
			groups.add(c.Name, c.Currency, MonthlyMinor(c))
		}
		out.Groups = groups.sorted(false)
	case "spending", "income", "count", "largest", "budget":
		cats, err := st.ListCategories(ctx, workspaceID)
		if err != nil {
			return nil, err
		}
		names, catID := map[string]string{}, ""
		for _, c := range cats {
			names[c.ID] = c.Name
			if q.Category != "" && c.Name == q.Category {
				catID = c.ID
			}
		}
		if q.Category != "" && catID == "" {
			return nil, ErrNoAnswer
		}
		if q.Kind == "budget" {
			return answerBudget(ctx, st, workspaceID, out, cats, catID, now)
		}
		f := domain.TransactionFilter{WorkspaceID: workspaceID, CategoryID: catID, ExcludeInternalTransfer: true, Unlimited: true, FromDate: from}
		if to != nil {
			last := to.Add(-time.Second)
			f.ToDate = &last
		}
		if q.Kind == "income" {
			f.Flow = "income"
		} else if q.Kind != "count" {
			f.Flow = "expenses"
		}
		txs, err := st.ListTransactions(ctx, f)
		if err != nil {
			return nil, err
		}
		groups, largest := newLines(), map[string]AnswerLine{}
		for _, t := range txs {
			if !sameMerchant(t.CounterpartyName, q.Merchant) {
				continue
			}
			amount := abs64(t.AmountMinor)
			sums.add("", t.Currency, amount)
			if out.BookingCount++; q.Kind != "largest" && len(out.Bookings) < maxAnswerBookings {
				out.Bookings = append(out.Bookings, AnswerBooking{t.ID, t.BookingDate, t.CounterpartyName, t.AmountMinor, t.Currency})
			}
			if amount > largest[t.Currency].AmountMinor {
				largest[t.Currency] = AnswerLine{Label: t.CounterpartyName, Currency: t.Currency, AmountMinor: amount, Count: 1, TransactionID: t.ID}
			}
			switch q.GroupBy {
			case "category":
				label := ""
				if t.CategoryID != nil {
					label = names[*t.CategoryID]
				}
				groups.add(label, t.Currency, amount)
			case "month":
				groups.add(t.BookingDate.Format("2006-01"), t.Currency, amount)
			case "merchant":
				label := t.CounterpartyName
				if m := merchants.Match(label); m != nil {
					label = m.Name
				}
				groups.add(label, t.Currency, amount)
			}
		}
		out.Groups = groups.sorted(q.GroupBy == "month")
		if q.Kind == "largest" {
			for _, l := range largest {
				out.Totals = append(out.Totals, l)
			}
			out.BookingCount = len(largest)
			sort.Slice(out.Totals, func(i, j int) bool { return out.Totals[i].Currency < out.Totals[j].Currency })
			return out, nil
		}
	default:
		return nil, ErrNoAnswer
	}
	out.Totals = sums.sorted(false)
	return out, nil
}

// answerBudget returns what is left: per budget as groups, the matching ones as totals.
func answerBudget(ctx context.Context, st *store.Store, workspaceID string, out *Answer, cats []domain.Category, catID string, now time.Time) (*Answer, error) {
	budgets, err := st.ListBudgets(ctx, workspaceID, "")
	if err != nil {
		return nil, err
	}
	var wanted []domain.Budget
	for _, b := range budgets {
		if catID == "" || b.CategoryID == catID {
			wanted = append(wanted, b)
		}
	}
	if len(wanted) == 0 || out.Query.Period != "this_month" {
		return nil, ErrNoAnswer
	}
	accts, err := st.ListAccounts(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	txs, err := st.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: workspaceID, ExcludeInternalTransfer: true, Unlimited: true})
	if err != nil {
		return nil, err
	}
	sums, groups := newLines(), newLines()
	for _, s := range ComputeBudgetStatuses(wanted, cats, accts, txs, now) {
		sums.add("", s.Currency, s.RemainingMinor)
		groups.add(s.CategoryName, s.Currency, s.RemainingMinor)
	}
	out.Totals, out.Groups = sums.sorted(false), groups.sorted(false)
	return out, nil
}

// sameMerchant compares by brand, else every wanted word must be in the name. Short words must
// stand alone there: "Eis" is not a part of "Reisen".
func sameMerchant(name, wanted string) bool {
	if wanted == "" {
		return true
	}
	if w := merchants.Match(wanted); w != nil {
		return merchants.Match(name) == w
	}
	name = privacy.Fold(name)
	split := func(s string) []string {
		return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	}
	words, want := split(name), split(privacy.Fold(wanted))
	for _, w := range want {
		if !slices.Contains(words, w) && (len([]rune(w)) < 5 || !strings.Contains(name, w)) {
			return false
		}
	}
	return len(want) > 0
}

func queryRange(period string, now time.Time) (from, to *time.Time, ok bool) {
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	month := day.AddDate(0, 0, 1-day.Day())
	year := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	span := func(a, b time.Time) (*time.Time, *time.Time, bool) { return &a, &b, true }
	switch period {
	case "all":
		return nil, nil, true
	case "this_month":
		return span(month, month.AddDate(0, 1, 0))
	case "last_month":
		return span(month.AddDate(0, -1, 0), month)
	case "this_year":
		return span(year, year.AddDate(1, 0, 0))
	case "last_year":
		return span(year.AddDate(-1, 0, 0), year)
	case "last_30_days":
		return span(day.AddDate(0, 0, -29), day.AddDate(0, 0, 1))
	case "last_12_months":
		return span(month.AddDate(0, -11, 0), month.AddDate(0, 1, 0))
	}
	if t, err := time.Parse("2006-01", period); err == nil {
		return span(t, t.AddDate(0, 1, 0))
	}
	if t, err := time.Parse("2006", period); err == nil {
		return span(t, t.AddDate(1, 0, 0))
	}
	return nil, nil, false
}

type lines map[[2]string]*AnswerLine

func newLines() lines { return lines{} }

func (l lines) add(label, currency string, amount int64) {
	k := [2]string{label, currency}
	if l[k] == nil {
		l[k] = &AnswerLine{Label: label, Currency: currency}
	}
	l[k].AmountMinor += amount
	l[k].Count++
}

func (l lines) sorted(byLabel bool) []AnswerLine {
	out := make([]AnswerLine, 0, len(l))
	for _, v := range l {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Currency != b.Currency {
			return a.Currency < b.Currency
		}
		if !byLabel && a.AmountMinor != b.AmountMinor {
			return a.AmountMinor > b.AmountMinor
		}
		return a.Label < b.Label
	})
	return out
}
