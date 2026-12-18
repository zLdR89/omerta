package intel

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

// DigestCurrencyTotals summarizes cashflow and top spending category per currency (strict int64 minor units).
type DigestCurrencyTotals struct {
	Currency               string `json:"currency"`
	InflowMinor            int64  `json:"inflow_minor"`
	OutflowMinor           int64  `json:"outflow_minor"`
	NetMinor               int64  `json:"net_minor"`
	TxCount                int    `json:"tx_count"`
	TopCategoryName        string `json:"top_category_name,omitempty"`
	TopCategoryMinor       int64  `json:"top_category_minor,omitempty"`
	UpcomingFixedMinor     int64  `json:"upcoming_fixed_minor"`
	FreeToSpendMinor       int64  `json:"free_to_spend_minor"`
	CurrentCashLiquidMinor int64  `json:"current_cash_liquid_minor"`
}

// FinancialDigest is a strictly PII-free weekly or monthly financial summary ready for webhook delivery or API preview.
type FinancialDigest struct {
	WorkspaceID        string                 `json:"workspace_id"`
	WorkspaceName      string                 `json:"workspace_name"`
	Period             string                 `json:"period"` // "weekly" or "monthly"
	PeriodLabel        string                 `json:"period_label"`
	FromDate           string                 `json:"from_date"`
	ToDate             string                 `json:"to_date"`
	Currencies         []DigestCurrencyTotals `json:"currencies"`
	BudgetWarnings     int                    `json:"budget_warnings"`
	BudgetExceeded     int                    `json:"budget_exceeded"`
	ExpiringConsents   int                    `json:"expiring_consents"`
	PriceIncreaseCount int                    `json:"price_increase_count"`
	Title              string                 `json:"title"`
	Message            string                 `json:"message"`
}

// ComputeFinancialDigest aggregates a strictly PII-free weekly (last 7 days) or monthly
// (current calendar month) financial digest using exact int64 minor units (zero floating point).
func ComputeFinancialDigest(
	ws domain.Workspace,
	period string,
	accounts []domain.Account,
	txs []domain.Transaction,
	categories []domain.Category,
	contracts []domain.Contract,
	budgets []domain.Budget,
	connections []domain.Connection,
	now time.Time,
) FinancialDigest {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	now = now.UTC()
	p := strings.ToLower(strings.TrimSpace(period))
	if p != "monthly" {
		p = "weekly"
	}

	var from, to time.Time
	var label string
	horizonDays := 7
	if p == "monthly" {
		from = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		to = now
		label = now.Format("2006-01")
		horizonDays = 30
	} else {
		endDay := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, time.UTC)
		from = endDay.AddDate(0, 0, -6).Truncate(24 * time.Hour)
		to = endDay
		isoYear, isoWeek := now.ISOWeek()
		label = fmt.Sprintf("%04d-W%02d", isoYear, isoWeek)
	}

	// Filter non-transfer transactions within [from, to].
	windowTxs := make([]domain.Transaction, 0, len(txs))
	for _, tx := range txs {
		if tx.IsInternalTransfer {
			continue
		}
		bd := tx.BookingDate.UTC()
		if !bd.Before(from) && !bd.After(to) {
			windowTxs = append(windowTxs, tx)
		}
	}

	summaries := ComputeSpendingSummary(windowTxs, categories)
	forecasts := ComputeCashflowForecast(accounts, contracts, now, horizonDays)
	fcByCur := make(map[string]CurrencyForecast, len(forecasts))
	for _, fc := range forecasts {
		fcByCur[strings.ToUpper(fc.Currency)] = fc
	}

	curMap := make(map[string]*DigestCurrencyTotals)
	ensure := func(cur string) *DigestCurrencyTotals {
		c := strings.ToUpper(strings.TrimSpace(cur))
		if c == "" {
			c = "EUR"
		}
		d, ok := curMap[c]
		if !ok {
			d = &DigestCurrencyTotals{Currency: c}
			curMap[c] = d
		}
		return d
	}

	for _, s := range summaries {
		d := ensure(s.Currency)
		d.InflowMinor = s.InflowMinor
		d.OutflowMinor = s.OutflowMinor
		d.NetMinor = s.NetMinor
		d.TxCount = s.TxCount
		for _, cat := range s.ByCategory {
			if cat.OutflowMinor > d.TopCategoryMinor {
				d.TopCategoryMinor = cat.OutflowMinor
				d.TopCategoryName = cat.CategoryName
			}
		}
	}
	for _, fc := range forecasts {
		d := ensure(fc.Currency)
		d.UpcomingFixedMinor = fc.UpcomingFixedMinor
		d.FreeToSpendMinor = fc.FreeToSpendMinor
		d.CurrentCashLiquidMinor = fc.CurrentBalanceMinor
	}
	// Ensure forecasts populate even if summary already created the currency entry.
	for cur, d := range curMap {
		if fc, ok := fcByCur[cur]; ok {
			d.UpcomingFixedMinor = fc.UpcomingFixedMinor
			d.FreeToSpendMinor = fc.FreeToSpendMinor
			d.CurrentCashLiquidMinor = fc.CurrentBalanceMinor
		}
	}

	currencies := make([]DigestCurrencyTotals, 0, len(curMap))
	for _, d := range curMap {
		currencies = append(currencies, *d)
	}
	sort.Slice(currencies, func(i, j int) bool {
		return currencies[i].Currency < currencies[j].Currency
	})

	budgetWarn, budgetExc := 0, 0
	for _, bs := range ComputeBudgetStatuses(budgets, categories, accounts, txs, now) {
		switch bs.Status {
		case "warning":
			budgetWarn++
		case "exceeded":
			budgetExc++
		}
	}

	expiring := 0
	for _, conn := range connections {
		if conn.Status == "expired" {
			expiring++
			continue
		}
		if conn.ConsentExpiresAt != nil {
			days := int(conn.ConsentExpiresAt.UTC().Sub(now).Hours() / 24)
			if days <= 14 {
				expiring++
			}
		}
	}

	priceAlerts := DetectPriceIncreasesFromContracts(ws.ID, contracts, txs)

	periodWord := "Weekly"
	if p == "monthly" {
		periodWord = "Monthly"
	}
	title := fmt.Sprintf("Omerta %s Digest — %s (%s)", periodWord, ws.Name, label)

	var lines []string
	for _, c := range currencies {
		line := fmt.Sprintf(
			"%s: In +%s | Out -%s | Net %s | Upcoming (%dd) %s | Free %s",
			c.Currency,
			domain.FormatMinor(c.InflowMinor, c.Currency),
			domain.FormatMinor(c.OutflowMinor, c.Currency),
			domain.FormatMinor(c.NetMinor, c.Currency),
			horizonDays,
			domain.FormatMinor(c.UpcomingFixedMinor, c.Currency),
			domain.FormatMinor(c.FreeToSpendMinor, c.Currency),
		)
		if c.TopCategoryName != "" && c.TopCategoryMinor > 0 {
			line += fmt.Sprintf(" | Top: %s (%s)", c.TopCategoryName, domain.FormatMinor(c.TopCategoryMinor, c.Currency))
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		lines = append(lines, "No transactions recorded in this period.")
	}
	var notes []string
	if budgetExc > 0 {
		notes = append(notes, fmt.Sprintf("%d budget(s) exceeded", budgetExc))
	}
	if budgetWarn > 0 {
		notes = append(notes, fmt.Sprintf("%d budget warning(s)", budgetWarn))
	}
	if len(priceAlerts) > 0 {
		notes = append(notes, fmt.Sprintf("%d price increase alert(s)", len(priceAlerts)))
	}
	if expiring > 0 {
		notes = append(notes, fmt.Sprintf("%d bank consent(s) expiring soon", expiring))
	}
	if len(notes) > 0 {
		lines = append(lines, "Attention: "+strings.Join(notes, ", ")+".")
	}

	return FinancialDigest{
		WorkspaceID:        ws.ID,
		WorkspaceName:      ws.Name,
		Period:             p,
		PeriodLabel:        label,
		FromDate:           from.Format("2006-01-02"),
		ToDate:             to.Format("2006-01-02"),
		Currencies:         currencies,
		BudgetWarnings:     budgetWarn,
		BudgetExceeded:     budgetExc,
		ExpiringConsents:   expiring,
		PriceIncreaseCount: len(priceAlerts),
		Title:              title,
		Message:            strings.Join(lines, "\n"),
	}
}
