package intel

import (
	"sort"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

// CategorySpending holds aggregated minor-unit totals for a category.
type CategorySpending struct {
	CategoryID   string `json:"category_id,omitempty"`
	CategoryName string `json:"category_name"`
	Currency     string `json:"currency"`
	TotalMinor   int64  `json:"total_minor"` // outflow stored as negative or net sum
	OutflowMinor int64  `json:"outflow_minor"`
	InflowMinor  int64  `json:"inflow_minor"`
	TxCount      int    `json:"tx_count"`
}

// CurrencySummary aggregates inflows, outflows, and net cashflow per currency.
type CurrencySummary struct {
	Currency     string             `json:"currency"`
	InflowMinor  int64              `json:"inflow_minor"`
	OutflowMinor int64              `json:"outflow_minor"` // positive magnitude of expenses
	NetMinor     int64              `json:"net_minor"`
	TxCount      int                `json:"tx_count"`
	ByCategory   []CategorySpending `json:"by_category"`
}

// ComputeSpendingSummary summarizes transactions (excluding internal transfers) strictly in int64 minor units.
func ComputeSpendingSummary(txs []domain.Transaction, categories []domain.Category) []CurrencySummary {
	catNames := make(map[string]string, len(categories))
	for _, c := range categories {
		catNames[c.ID] = c.Name
	}

	byCurrency := make(map[string]*CurrencySummary)
	catTotals := make(map[string]map[string]*CategorySpending)

	for _, tx := range txs {
		if tx.IsInternalTransfer {
			continue
		}
		cur := strings.ToUpper(tx.Currency)
		if cur == "" {
			cur = "EUR"
		}
		cs, ok := byCurrency[cur]
		if !ok {
			cs = &CurrencySummary{Currency: cur}
			byCurrency[cur] = cs
			catTotals[cur] = make(map[string]*CategorySpending)
		}

		cs.TxCount++
		cs.NetMinor += tx.AmountMinor
		if tx.AmountMinor >= 0 {
			cs.InflowMinor += tx.AmountMinor
		} else {
			cs.OutflowMinor += -tx.AmountMinor
		}

		catID := "uncategorized"
		catName := "Uncategorized"
		if tx.CategoryID != nil && *tx.CategoryID != "" {
			catID = *tx.CategoryID
			if n, exists := catNames[catID]; exists {
				catName = n
			} else {
				catName = catID
			}
		}

		bucket, ok := catTotals[cur][catID]
		if !ok {
			bucket = &CategorySpending{
				CategoryID:   catID,
				CategoryName: catName,
				Currency:     cur,
			}
			catTotals[cur][catID] = bucket
		}
		bucket.TxCount++
		bucket.TotalMinor += tx.AmountMinor
		if tx.AmountMinor >= 0 {
			bucket.InflowMinor += tx.AmountMinor
		} else {
			bucket.OutflowMinor += -tx.AmountMinor
		}
	}

	var out []CurrencySummary
	for cur, cs := range byCurrency {
		for _, b := range catTotals[cur] {
			cs.ByCategory = append(cs.ByCategory, *b)
		}
		sort.Slice(cs.ByCategory, func(i, j int) bool {
			return cs.ByCategory[i].OutflowMinor > cs.ByCategory[j].OutflowMinor
		})
		out = append(out, *cs)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Currency < out[j].Currency
	})
	return out
}

// UpcomingObligation represents an expected contract payment within the forecast horizon.
type UpcomingObligation struct {
	ContractID   string    `json:"contract_id,omitempty"`
	ProviderName string    `json:"provider_name"`
	MerchantLogo string    `json:"merchant_logo,omitempty"`
	DueDate      time.Time `json:"due_date"`
	AmountMinor  int64     `json:"amount_minor"`
	Currency     string    `json:"currency"`
}

// CurrencyForecast holds liquidity and free-to-spend projections per currency (int64 minor units).
type CurrencyForecast struct {
	Currency            string               `json:"currency"`
	HorizonDays         int                  `json:"horizon_days"`
	CurrentBalanceMinor int64                `json:"current_balance_minor"`
	UpcomingFixedMinor  int64                `json:"upcoming_fixed_minor"`
	FreeToSpendMinor    int64                `json:"free_to_spend_minor"`
	UpcomingObligations []UpcomingObligation `json:"upcoming_obligations"`
	// UpcomingIncome lists expected recurring income (salary etc.) in the same window.
	// It never reduces free-to-spend; clients use it for the forecast in the booking list.
	UpcomingIncome []UpcomingObligation `json:"upcoming_income"`
}

// ComputeCashflowForecast computes current liquidity, upcoming active contract obligations,
// and free-to-spend liquidity over horizonDays (default 30) using exact int64 minor units.
func ComputeCashflowForecast(accounts []domain.Account, contracts []domain.Contract, now time.Time, horizonDays int) []CurrencyForecast {
	if horizonDays <= 0 {
		horizonDays = 30
	}
	if horizonDays > 365 {
		horizonDays = 365
	}
	nowUTC := now.UTC()
	cutoff := nowUTC.AddDate(0, 0, horizonDays)

	byCurrency := make(map[string]*CurrencyForecast)
	ensure := func(cur string) *CurrencyForecast {
		cur = strings.ToUpper(strings.TrimSpace(cur))
		if cur == "" {
			cur = "EUR"
		}
		cf, ok := byCurrency[cur]
		if !ok {
			cf = &CurrencyForecast{Currency: cur, HorizonDays: horizonDays,
				UpcomingObligations: []UpcomingObligation{}, UpcomingIncome: []UpcomingObligation{}}
			byCurrency[cur] = cf
		}
		return cf
	}

	for _, acc := range accounts {
		cf := ensure(acc.Currency)
		cf.CurrentBalanceMinor += acc.BalanceMinor
	}

	for _, c := range contracts {
		if c.Status != "active" || c.NextDueDate == nil || c.AmountMinor <= 0 || ContractLapsed(c, nowUTC) {
			continue
		}
		income := c.Kind == domain.ContractKindIncome
		stepDays := c.IntervalDays
		if stepDays <= 0 {
			stepDays = 30
		}
		due := c.NextDueDate.UTC()
		// Advance past due dates into the active forecast window.
		for due.Before(nowUTC) {
			due = due.AddDate(0, 0, stepDays)
		}
		for !due.After(cutoff) {
			cf := ensure(c.Currency)
			item := UpcomingObligation{
				ContractID:   c.ID,
				ProviderName: c.ProviderName,
				MerchantLogo: c.MerchantLogo,
				DueDate:      due,
				AmountMinor:  c.AmountMinor,
				Currency:     cf.Currency,
			}
			if income {
				cf.UpcomingIncome = append(cf.UpcomingIncome, item)
			} else {
				cf.UpcomingFixedMinor += c.AmountMinor
				cf.UpcomingObligations = append(cf.UpcomingObligations, item)
			}
			due = due.AddDate(0, 0, stepDays)
		}
	}

	var out []CurrencyForecast
	for _, cf := range byCurrency {
		cf.FreeToSpendMinor = cf.CurrentBalanceMinor - cf.UpcomingFixedMinor
		sort.Slice(cf.UpcomingObligations, func(i, j int) bool {
			return cf.UpcomingObligations[i].DueDate.Before(cf.UpcomingObligations[j].DueDate)
		})
		sort.Slice(cf.UpcomingIncome, func(i, j int) bool {
			return cf.UpcomingIncome[i].DueDate.Before(cf.UpcomingIncome[j].DueDate)
		})
		out = append(out, *cf)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Currency < out[j].Currency
	})
	return out
}

// MonthlyCashflowBucket holds exact int64 minor-unit monthly inflows, outflows, and net totals.
type MonthlyCashflowBucket struct {
	Month        string `json:"month"` // YYYY-MM
	Currency     string `json:"currency"`
	InflowMinor  int64  `json:"inflow_minor"`
	OutflowMinor int64  `json:"outflow_minor"`
	NetMinor     int64  `json:"net_minor"`
	TxCount      int    `json:"tx_count"`
}

// PersonBreakdown holds aggregated minor-unit inflows, outflows, net cashflow, and balances per person.
type PersonBreakdown struct {
	PersonID     string `json:"person_id,omitempty"`
	PersonName   string `json:"person_name"`
	Color        string `json:"color,omitempty"`
	IsShared     bool   `json:"is_shared"`
	Currency     string `json:"currency"`
	BalanceMinor int64  `json:"balance_minor"`
	InflowMinor  int64  `json:"inflow_minor"`
	OutflowMinor int64  `json:"outflow_minor"`
	NetMinor     int64  `json:"net_minor"`
	TxCount      int    `json:"tx_count"`
}

// ComputeMonthlyCashflow aggregates transactions (excluding internal transfers) by YYYY-MM and currency.
func ComputeMonthlyCashflow(txs []domain.Transaction) []MonthlyCashflowBucket {
	type key struct {
		month    string
		currency string
	}
	buckets := make(map[key]*MonthlyCashflowBucket)
	for _, tx := range txs {
		if tx.IsInternalTransfer {
			continue
		}
		cur := strings.ToUpper(strings.TrimSpace(tx.Currency))
		if cur == "" {
			cur = "EUR"
		}
		month := tx.BookingDate.UTC().Format("2006-01")
		k := key{month: month, currency: cur}
		b, ok := buckets[k]
		if !ok {
			b = &MonthlyCashflowBucket{Month: month, Currency: cur}
			buckets[k] = b
		}
		b.TxCount++
		b.NetMinor += tx.AmountMinor
		if tx.AmountMinor >= 0 {
			b.InflowMinor += tx.AmountMinor
		} else {
			b.OutflowMinor += -tx.AmountMinor
		}
	}

	out := make([]MonthlyCashflowBucket, 0, len(buckets))
	for _, b := range buckets {
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Month != out[j].Month {
			return out[i].Month < out[j].Month
		}
		return out[i].Currency < out[j].Currency
	})
	return out
}

// ComputePersonBreakdown aggregates account balances and transaction cashflows by person & currency.
// Transactions inherit their account's person_id when tx.PersonID is nil.
func ComputePersonBreakdown(
	accounts []domain.Account,
	txs []domain.Transaction,
	persons []domain.Person,
) []PersonBreakdown {
	personMap := make(map[string]domain.Person, len(persons))
	for _, p := range persons {
		personMap[p.ID] = p
	}
	acctPerson := make(map[string]string, len(accounts))
	for _, a := range accounts {
		if a.PersonID != nil && *a.PersonID != "" {
			acctPerson[a.ID] = *a.PersonID
		}
	}

	type key struct {
		personID string
		currency string
	}
	buckets := make(map[key]*PersonBreakdown)
	ensure := func(pid, cur string) *PersonBreakdown {
		cur = strings.ToUpper(strings.TrimSpace(cur))
		if cur == "" {
			cur = "EUR"
		}
		k := key{personID: pid, currency: cur}
		b, ok := buckets[k]
		if !ok {
			name := "Unassigned"
			color := ""
			shared := false
			if pid != "" {
				if p, exists := personMap[pid]; exists {
					name = p.Name
					color = p.Color
					shared = p.IsShared
				} else {
					name = pid
				}
			}
			b = &PersonBreakdown{
				PersonID:   pid,
				PersonName: name,
				Color:      color,
				IsShared:   shared,
				Currency:   cur,
			}
			buckets[k] = b
		}
		return b
	}

	for _, a := range accounts {
		pid := ""
		if a.PersonID != nil {
			pid = *a.PersonID
		}
		b := ensure(pid, a.Currency)
		b.BalanceMinor += a.BalanceMinor
	}

	for _, tx := range txs {
		if tx.IsInternalTransfer {
			continue
		}
		pid := ""
		if tx.PersonID != nil && *tx.PersonID != "" {
			pid = *tx.PersonID
		} else if ap, ok := acctPerson[tx.AccountID]; ok {
			pid = ap
		}
		b := ensure(pid, tx.Currency)
		b.TxCount++
		b.NetMinor += tx.AmountMinor
		if tx.AmountMinor >= 0 {
			b.InflowMinor += tx.AmountMinor
		} else {
			b.OutflowMinor += -tx.AmountMinor
		}
	}

	out := make([]PersonBreakdown, 0, len(buckets))
	for _, b := range buckets {
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Currency != out[j].Currency {
			return out[i].Currency < out[j].Currency
		}
		if out[i].PersonID == "" && out[j].PersonID != "" {
			return false
		}
		if out[i].PersonID != "" && out[j].PersonID == "" {
			return true
		}
		return out[i].OutflowMinor > out[j].OutflowMinor
	})
	return out
}
