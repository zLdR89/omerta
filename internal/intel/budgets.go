package intel

import (
	"sort"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

// BudgetStatus reports exact int64 minor-unit actual spend vs. limit for a budget.
type BudgetStatus struct {
	BudgetID          string  `json:"budget_id"`
	CategoryID        string  `json:"category_id"`
	CategoryName      string  `json:"category_name"`
	PersonID          *string `json:"person_id,omitempty"`
	Period            string  `json:"period"` // "monthly", "yearly"
	PeriodLabel       string  `json:"period_label"`
	Currency          string  `json:"currency"`
	LimitMinor        int64   `json:"limit_minor"`
	SpentMinor        int64   `json:"spent_minor"`
	RemainingMinor    int64   `json:"remaining_minor"`
	PercentUsed       int     `json:"percent_used"`
	AlertThresholdPct int     `json:"alert_threshold_pct"`
	Status            string  `json:"status"` // "ok", "warning", "exceeded"
}

// ComputeBudgetStatuses evaluates spending against configured budgets strictly in int64 minor units.
func ComputeBudgetStatuses(
	budgets []domain.Budget,
	categories []domain.Category,
	accounts []domain.Account,
	txs []domain.Transaction,
	refTime time.Time,
) []BudgetStatus {
	if refTime.IsZero() {
		refTime = time.Now().UTC()
	}
	catNames := make(map[string]string, len(categories))
	for _, c := range categories {
		catNames[c.ID] = c.Name
	}
	acctPerson := make(map[string]string, len(accounts))
	for _, a := range accounts {
		if a.PersonID != nil && *a.PersonID != "" {
			acctPerson[a.ID] = *a.PersonID
		}
	}

	monthStart := time.Date(refTime.Year(), refTime.Month(), 1, 0, 0, 0, 0, time.UTC)
	monthEnd := monthStart.AddDate(0, 1, 0)
	yearStart := time.Date(refTime.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	yearEnd := yearStart.AddDate(1, 0, 0)

	out := make([]BudgetStatus, 0, len(budgets))
	for _, b := range budgets {
		var from, to time.Time
		var label string
		if b.Period == "yearly" {
			from, to = yearStart, yearEnd
			label = refTime.UTC().Format("2006")
		} else {
			from, to = monthStart, monthEnd
			label = refTime.UTC().Format("2006-01")
		}

		cur := strings.ToUpper(strings.TrimSpace(b.Currency))
		if cur == "" {
			cur = "EUR"
		}

		var spent int64
		for _, tx := range txs {
			if tx.IsInternalTransfer || tx.AmountMinor >= 0 {
				continue
			}
			if !strings.EqualFold(tx.Currency, cur) {
				continue
			}
			if tx.CategoryID == nil || *tx.CategoryID != b.CategoryID {
				continue
			}
			bd := tx.BookingDate.UTC()
			if bd.Before(from) || !bd.Before(to) {
				continue
			}
			if b.PersonID != nil && *b.PersonID != "" {
				txPerson := ""
				if tx.PersonID != nil && *tx.PersonID != "" {
					txPerson = *tx.PersonID
				} else {
					txPerson = acctPerson[tx.AccountID]
				}
				if txPerson != *b.PersonID {
					continue
				}
			}
			spent += -tx.AmountMinor
		}

		remaining := b.LimitMinor - spent
		pct := 0
		if b.LimitMinor > 0 {
			pct = int((spent * 100) / b.LimitMinor)
		}
		threshold := b.AlertThresholdPct
		if threshold <= 0 {
			threshold = 80
		}
		status := "ok"
		if b.LimitMinor > 0 && spent >= b.LimitMinor {
			status = "exceeded"
		} else if pct >= threshold {
			status = "warning"
		}

		catName := catNames[b.CategoryID]
		if catName == "" {
			catName = b.CategoryID
		}
		out = append(out, BudgetStatus{
			BudgetID:          b.ID,
			CategoryID:        b.CategoryID,
			CategoryName:      catName,
			PersonID:          b.PersonID,
			Period:            b.Period,
			PeriodLabel:       label,
			Currency:          cur,
			LimitMinor:        b.LimitMinor,
			SpentMinor:        spent,
			RemainingMinor:    remaining,
			PercentUsed:       pct,
			AlertThresholdPct: threshold,
			Status:            status,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].PercentUsed != out[j].PercentUsed {
			return out[i].PercentUsed > out[j].PercentUsed
		}
		return out[i].CategoryName < out[j].CategoryName
	})
	return out
}

// CurrencyNetWorth summarizes cash liquidity plus investment portfolio holdings per currency (int64 minor units).
type CurrencyNetWorth struct {
	Currency                string `json:"currency"`
	CashBalanceMinor        int64  `json:"cash_balance_minor"`
	PortfolioMarketMinor    int64  `json:"portfolio_market_minor"`
	PortfolioCostBasisMinor int64  `json:"portfolio_cost_basis_minor"`
	PortfolioGainMinor      int64  `json:"portfolio_gain_minor"`
	PortfolioGainBps        int64  `json:"portfolio_gain_bps"`
	TotalNetWorthMinor      int64  `json:"total_net_worth_minor"`
	AccountsCount           int    `json:"accounts_count"`
	HoldingsCount           int    `json:"holdings_count"`
}

// ComputeNetWorth aggregates cash accounts and investment holdings per currency strictly in int64 minor units.
func ComputeNetWorth(accounts []domain.Account, holdings []domain.HoldingDetail) []CurrencyNetWorth {
	byCur := make(map[string]*CurrencyNetWorth)
	ensure := func(cur string) *CurrencyNetWorth {
		cur = strings.ToUpper(strings.TrimSpace(cur))
		if cur == "" {
			cur = "EUR"
		}
		nw, ok := byCur[cur]
		if !ok {
			nw = &CurrencyNetWorth{Currency: cur}
			byCur[cur] = nw
		}
		return nw
	}

	for _, a := range accounts {
		nw := ensure(a.Currency)
		nw.CashBalanceMinor += a.BalanceMinor
		nw.AccountsCount++
	}
	for _, h := range holdings {
		nw := ensure(h.Currency)
		nw.PortfolioMarketMinor += h.MarketValueMinor
		nw.PortfolioCostBasisMinor += h.CostBasisMinor
		nw.HoldingsCount++
	}

	out := make([]CurrencyNetWorth, 0, len(byCur))
	for _, nw := range byCur {
		// An empty currency pocket (no money, no holdings) adds only a zero line.
		if len(byCur) > 1 && nw.CashBalanceMinor == 0 && nw.HoldingsCount == 0 {
			continue
		}
		nw.PortfolioGainMinor = nw.PortfolioMarketMinor - nw.PortfolioCostBasisMinor
		if nw.PortfolioCostBasisMinor > 0 {
			nw.PortfolioGainBps = (nw.PortfolioGainMinor * 10000) / nw.PortfolioCostBasisMinor
		}
		nw.TotalNetWorthMinor = nw.CashBalanceMinor + nw.PortfolioMarketMinor
		out = append(out, *nw)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Currency < out[j].Currency
	})
	return out
}
