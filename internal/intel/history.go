package intel

import (
	"sort"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

// MonthlyBalance is the summed balance of the given accounts at the end of a month
// (for the current month: now), in one currency.
type MonthlyBalance struct {
	Month        string `json:"month"` // YYYY-MM
	Currency     string `json:"currency"`
	BalanceMinor int64  `json:"balance_minor"`
}

// ComputeBalanceHistory walks back from today's balances: the balance at the end of
// a month is the current balance minus every booked transaction after that month.
// txs must hold all booked transactions of the accounts since the first month,
// internal transfers included, since they move money between the accounts.
func ComputeBalanceHistory(accounts []domain.Account, txs []domain.Transaction, months int, now time.Time) []MonthlyBalance {
	if months < 1 {
		months = 1
	}
	now = now.UTC()
	balances := map[string]int64{}
	currencyOf := map[string]string{}
	lastBooking := map[string]time.Time{}
	for _, tx := range txs {
		if tx.BookingDate.After(lastBooking[tx.AccountID]) {
			lastBooking[tx.AccountID] = tx.BookingDate
		}
	}
	for _, a := range accounts {
		if !BalanceKnown(a, lastBooking[a.ID], now) {
			continue
		}
		cur := normCurrency(a.Currency)
		currencyOf[a.ID] = cur
		balances[cur] += a.BalanceMinor
	}
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -(months - 1), 0)
	// after[i][cur]: sum of bookings dated after the end of month i.
	monthStarts := make([]time.Time, months)
	for i := range monthStarts {
		monthStarts[i] = first.AddDate(0, i, 0)
	}
	after := make([]map[string]int64, months)
	for i := range after {
		after[i] = map[string]int64{}
	}
	for _, tx := range txs {
		cur, ok := currencyOf[tx.AccountID]
		if !ok || tx.Status == "pending" {
			continue
		}
		d := tx.BookingDate.UTC()
		for i := range monthStarts {
			if !d.Before(monthStarts[i].AddDate(0, 1, 0)) {
				after[i][cur] += tx.AmountMinor
			}
		}
	}
	currencies := make([]string, 0, len(balances))
	for c := range balances {
		currencies = append(currencies, c)
	}
	sort.Strings(currencies)
	out := make([]MonthlyBalance, 0, months*len(currencies))
	for i, start := range monthStarts {
		for _, cur := range currencies {
			out = append(out, MonthlyBalance{
				Month:        start.Format("2006-01"),
				Currency:     cur,
				BalanceMinor: balances[cur] - after[i][cur],
			})
		}
	}
	return out
}

// BalanceKnown reports whether an account's balance can anchor its history. A
// statement-only import that ended a while ago sits at zero without that being its
// real balance; walking back from zero would invent a debt.
func BalanceKnown(a domain.Account, lastBooking, now time.Time) bool {
	return a.BalanceMinor != 0 || lastBooking.IsZero() || now.Sub(lastBooking) < 60*24*time.Hour
}

// MonthlyCategorySpend is what went out in one category in one month: outflows minus
// refunds booked to the same category, never below zero.
type MonthlyCategorySpend struct {
	Month        string  `json:"month"`
	Currency     string  `json:"currency"`
	CategoryID   *string `json:"category_id,omitempty"`
	CategoryName string  `json:"category_name"`
	OutflowMinor int64   `json:"outflow_minor"`
}

// ComputeMonthlyCategorySpend groups spending by month, currency and category.
// Internal transfers are left out; credits only count as refunds against a category
// that has outflows that month, so income categories drop out on their own.
func ComputeMonthlyCategorySpend(txs []domain.Transaction, categories []domain.Category) []MonthlyCategorySpend {
	byID := map[string]domain.Category{}
	for _, c := range categories {
		byID[c.ID] = c
	}
	type key struct{ month, cur, cat string }
	type acc struct {
		out, refunds int64
	}
	sums := map[key]*acc{}
	for _, tx := range txs {
		if tx.IsInternalTransfer || tx.AmountMinor == 0 {
			continue
		}
		cat := ""
		if tx.CategoryID != nil {
			cat = *tx.CategoryID
		}
		if cat == "" && tx.AmountMinor > 0 {
			continue // uncategorised credits are income, not refunds
		}
		k := key{tx.BookingDate.UTC().Format("2006-01"), normCurrency(tx.Currency), cat}
		a := sums[k]
		if a == nil {
			a = &acc{}
			sums[k] = a
		}
		if tx.AmountMinor < 0 {
			a.out += -tx.AmountMinor
		} else {
			a.refunds += tx.AmountMinor
		}
	}
	out := make([]MonthlyCategorySpend, 0, len(sums))
	for k, a := range sums {
		if a.out == 0 {
			continue
		}
		net := a.out - a.refunds
		if net < 0 {
			net = 0
		}
		row := MonthlyCategorySpend{Month: k.month, Currency: k.cur, OutflowMinor: net}
		if k.cat != "" {
			id := k.cat
			row.CategoryID = &id
			row.CategoryName = byID[k.cat].Name
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Month != out[j].Month {
			return out[i].Month < out[j].Month
		}
		if out[i].Currency != out[j].Currency {
			return out[i].Currency < out[j].Currency
		}
		return out[i].OutflowMinor > out[j].OutflowMinor
	})
	return out
}

func normCurrency(c string) string {
	c = strings.ToUpper(strings.TrimSpace(c))
	if c == "" {
		return "EUR"
	}
	return c
}
