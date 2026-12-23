package intel

import (
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

// PriceIncreaseAlert describes a detected recurring bill price hike using integer arithmetic only.
// IncreaseBps is basis points (100 bps = 1.00%).
type PriceIncreaseAlert struct {
	ContractID          string    `json:"contract_id,omitempty"`
	ProviderName        string    `json:"provider_name"`
	Currency            string    `json:"currency"`
	PreviousAmountMinor int64     `json:"previous_amount_minor"`
	CurrentAmountMinor  int64     `json:"current_amount_minor"`
	DeltaMinor          int64     `json:"delta_minor"`
	IncreaseBps         int64     `json:"increase_bps"`
	DetectedAt          time.Time `json:"detected_at"`
}

// DetectRecurringContracts clusters recurring outflow transactions by normalized counterparty
// and currency, infers cadence (monthly/quarterly/yearly/custom), predicts next due date,
// and flags price changes (all integer arithmetic, zero floats).
func DetectRecurringContracts(workspaceID string, txs []domain.Transaction) ([]domain.Contract, []PriceIncreaseAlert) {
	type clusterKey struct {
		provider string
		currency string
		income   bool
	}
	groups := make(map[clusterKey][]domain.Transaction)

	for _, tx := range txs {
		if tx.AmountMinor == 0 || tx.IsInternalTransfer || tx.Status == "pending" {
			continue
		}
		cp := normalizeProviderKey(tx.CounterpartyName)
		if cp == "" {
			continue
		}
		key := clusterKey{provider: cp, currency: strings.ToUpper(tx.Currency), income: tx.AmountMinor > 0}
		groups[key] = append(groups[key], tx)
	}

	var contracts []domain.Contract
	var alerts []PriceIncreaseAlert

	for key, list := range groups {
		if len(list) < 2 {
			continue
		}
		sort.Slice(list, func(i, j int) bool {
			return list[i].BookingDate.Before(list[j].BookingDate)
		})

		// Compute day gaps between consecutive bookings.
		var gaps []int
		for i := 1; i < len(list); i++ {
			days := int(list[i].BookingDate.Sub(list[i-1].BookingDate).Hours() / 24)
			if days > 0 {
				gaps = append(gaps, days)
			}
		}
		if len(gaps) == 0 {
			continue
		}

		medianGap := medianInt(gaps)
		intervalName, canonicalDays, tolerance := classifyInterval(medianGap)

		// Require >= 3 occurrences unless yearly (~365d). Income needs 3 in any case:
		// one-off refunds or gifts a year apart are no salary.
		if (intervalName != "yearly" || key.income) && len(list) < 3 {
			continue
		}
		if intervalName == "" {
			continue
		}

		// Measure interval consistency (percentage of gaps within tolerance).
		matchingGaps := 0
		for _, g := range gaps {
			diff := g - medianGap
			if diff < 0 {
				diff = -diff
			}
			if diff <= tolerance {
				matchingGaps++
			}
		}
		consistencyPct := (matchingGaps * 100) / len(gaps)
		if consistencyPct < 60 {
			continue
		}

		// Analyze amounts (absolute minor units).
		latest := list[len(list)-1]
		latestAbs := abs64(latest.AmountMinor)
		prev := list[len(list)-2]
		prevAbs := abs64(prev.AmountMinor)

		// Check amount stability (allow up to 50% drift for genuine price hikes, reject wild noise).
		maxAllowedDiff := prevAbs / 2
		if maxAllowedDiff < 500 {
			maxAllowedDiff = 500
		}
		amtDiff := latestAbs - prevAbs
		if amtDiff < 0 {
			amtDiff = -amtDiff
		}
		amountScore := 30
		if amtDiff == 0 {
			amountScore = 30
		} else if amtDiff <= maxAllowedDiff {
			amountScore = 20
		} else {
			// Too erratic to be a recurring fixed contract.
			continue
		}

		confidence := (consistencyPct*50)/100 + amountScore + minInt(len(list)*5, 20)
		if confidence > 99 {
			confidence = 99
		}

		nextDue := latest.BookingDate.UTC().AddDate(0, 0, canonicalDays)
		displayName := strings.TrimSpace(latest.CounterpartyName)
		if displayName == "" {
			displayName = key.provider
		}

		var prevAmtPtr *int64
		if latestAbs != prevAbs {
			p := prevAbs
			prevAmtPtr = &p
		}

		c := domain.Contract{
			WorkspaceID:         workspaceID,
			Name:                displayName,
			ProviderName:        displayName,
			CategoryID:          latest.CategoryID,
			AmountMinor:         latestAbs,
			PreviousAmountMinor: prevAmtPtr,
			Currency:            key.currency,
			Interval:            intervalName,
			IntervalDays:        canonicalDays,
			NextDueDate:         &nextDue,
			ConfidenceScore:     confidence,
			DetectionSource:     "heuristic",
			Status:              "active",
			Kind:                domain.ContractKindExpense,
		}
		if key.income {
			c.Kind = domain.ContractKindIncome
		}
		contracts = append(contracts, c)

		if !key.income && latestAbs > prevAbs && prevAbs > 0 {
			delta := latestAbs - prevAbs
			bps := (delta * 10000) / prevAbs
			alerts = append(alerts, PriceIncreaseAlert{
				ProviderName:        displayName,
				Currency:            key.currency,
				PreviousAmountMinor: prevAbs,
				CurrentAmountMinor:  latestAbs,
				DeltaMinor:          delta,
				IncreaseBps:         bps,
				DetectedAt:          latest.BookingDate.UTC(),
			})
		}
	}

	sort.Slice(contracts, func(i, j int) bool {
		return contracts[i].ProviderName < contracts[j].ProviderName
	})
	sort.Slice(alerts, func(i, j int) bool {
		return alerts[i].ProviderName < alerts[j].ProviderName
	})
	return contracts, alerts
}

// DetectPriceIncreasesFromContracts inspects persisted contracts that have PreviousAmountMinor
// recorded and merges them with any fresh heuristic price-hike alerts.
func DetectPriceIncreasesFromContracts(workspaceID string, contracts []domain.Contract, txs []domain.Transaction) []PriceIncreaseAlert {
	seen := make(map[string]bool)
	var out []PriceIncreaseAlert

	for _, c := range contracts {
		if c.Status != "active" || c.PreviousAmountMinor == nil {
			continue
		}
		prev := *c.PreviousAmountMinor
		if c.AmountMinor > prev && prev > 0 {
			delta := c.AmountMinor - prev
			key := strings.ToLower(c.ProviderName) + "|" + c.Currency
			seen[key] = true
			out = append(out, PriceIncreaseAlert{
				ContractID:          c.ID,
				ProviderName:        c.ProviderName,
				Currency:            c.Currency,
				PreviousAmountMinor: prev,
				CurrentAmountMinor:  c.AmountMinor,
				DeltaMinor:          delta,
				IncreaseBps:         (delta * 10000) / prev,
				DetectedAt:          c.UpdatedAt,
			})
		}
	}

	_, detectedAlerts := DetectRecurringContracts(workspaceID, txs)
	for _, a := range detectedAlerts {
		key := strings.ToLower(a.ProviderName) + "|" + a.Currency
		if !seen[key] {
			seen[key] = true
			out = append(out, a)
		}
	}
	return out
}

func normalizeProviderKey(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		return ""
	}
	// Strip common German SEPA remittance/mandate prefixes if leaked into counterparty labels.
	for _, sep := range []string{"eref+", "mref+", "kref+", "svwz+", "cred+"} {
		if idx := strings.Index(s, sep); idx >= 0 {
			s = strings.TrimSpace(s[:idx])
		}
	}
	// Strip digits/reference suffixes often appended by banks (e.g. "Stream Co #12345").
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || r == ' ' || r == 'ä' || r == 'ö' || r == 'ü' || r == 'ß' {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// MatchContractID returns the matching contract ID for a transaction based on normalized provider key & currency.
func MatchContractID(tx domain.Transaction, contracts []domain.Contract) string {
	if tx.AmountMinor == 0 || tx.IsInternalTransfer {
		return ""
	}
	income := tx.AmountMinor > 0
	txKey := normalizeProviderKey(tx.CounterpartyName)
	if txKey == "" {
		return ""
	}
	for _, c := range contracts {
		if c.Status == "dismissed" || !strings.EqualFold(c.Currency, tx.Currency) || (c.Kind == domain.ContractKindIncome) != income {
			continue
		}
		cKey := normalizeProviderKey(c.ProviderName)
		if cKey != "" && cKey == txKey {
			return c.ID
		}
	}
	return ""
}

func classifyInterval(medianDays int) (name string, canonicalDays int, tolerance int) {
	switch {
	case medianDays >= 25 && medianDays <= 35:
		return "monthly", 30, 5
	case medianDays >= 80 && medianDays <= 100:
		return "quarterly", 90, 10
	case medianDays >= 350 && medianDays <= 380:
		return "yearly", 365, 15
	case medianDays >= 7 && medianDays <= 20:
		return "custom", medianDays, 3
	default:
		return "", 0, 0
	}
}

func medianInt(vals []int) int {
	cp := append([]int(nil), vals...)
	sort.Ints(cp)
	mid := len(cp) / 2
	if len(cp)%2 == 1 {
		return cp[mid]
	}
	return (cp[mid-1] + cp[mid]) / 2
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// ContractLapsed reports an active contract whose expected payment is long overdue:
// more than half an interval plus two weeks past its next due date. Such contracts
// have most likely ended (the bookings stopped) and are left out of totals.
func ContractLapsed(c domain.Contract, now time.Time) bool {
	if c.Status != "active" || c.NextDueDate == nil {
		return false
	}
	step := c.IntervalDays
	if step <= 0 {
		step = 30
	}
	grace := time.Duration(step/2+14) * 24 * time.Hour
	return now.Sub(*c.NextDueDate) > grace
}

// InferContract builds a contract from bookings the user picked: provider and amount
// from the latest booking, the interval from the gaps between them (monthly when
// only one booking is given) and the next due date one interval after the latest.
func InferContract(workspaceID string, txs []domain.Transaction) (domain.Contract, error) {
	if len(txs) == 0 {
		return domain.Contract{}, errors.New("no transactions given")
	}
	list := append([]domain.Transaction(nil), txs...)
	sort.Slice(list, func(i, j int) bool { return list[i].BookingDate.Before(list[j].BookingDate) })
	income := list[0].AmountMinor > 0
	cur := strings.ToUpper(list[0].Currency)
	for _, t := range list {
		if (t.AmountMinor > 0) != income || t.AmountMinor == 0 {
			return domain.Contract{}, errors.New("transactions must all be costs or all be income")
		}
		if strings.ToUpper(t.Currency) != cur {
			return domain.Contract{}, errors.New("transactions must share one currency")
		}
	}
	interval, days := "monthly", 30
	if len(list) > 1 {
		var gaps []int
		for i := 1; i < len(list); i++ {
			if d := int(list[i].BookingDate.Sub(list[i-1].BookingDate).Hours() / 24); d > 0 {
				gaps = append(gaps, d)
			}
		}
		if len(gaps) > 0 {
			med := medianInt(gaps)
			if name, canonical, _ := classifyInterval(med); name != "" {
				interval, days = name, canonical
			} else if med > 0 {
				interval, days = "custom", med
			}
		}
	}
	latest := list[len(list)-1]
	name := strings.TrimSpace(latest.CounterpartyName)
	if name == "" {
		name = strings.TrimSpace(latest.RemittanceInfo)
	}
	if name == "" {
		return domain.Contract{}, errors.New("the latest transaction has no counterparty")
	}
	if len([]rune(name)) > 80 {
		name = string([]rune(name)[:80])
	}
	next := latest.BookingDate.UTC().AddDate(0, 0, days)
	if interval == "monthly" {
		next = latest.BookingDate.UTC().AddDate(0, 1, 0)
	} else if interval == "quarterly" {
		next = latest.BookingDate.UTC().AddDate(0, 3, 0)
	} else if interval == "yearly" {
		next = latest.BookingDate.UTC().AddDate(1, 0, 0)
	}
	c := domain.Contract{
		WorkspaceID:     workspaceID,
		Name:            name,
		ProviderName:    name,
		CategoryID:      latest.CategoryID,
		AmountMinor:     abs64(latest.AmountMinor),
		Currency:        cur,
		Interval:        interval,
		IntervalDays:    days,
		NextDueDate:     &next,
		ConfidenceScore: 100,
		DetectionSource: "manual",
		Status:          "active",
		Kind:            domain.ContractKindExpense,
	}
	if income {
		c.Kind = domain.ContractKindIncome
	}
	return c, nil
}

// MonthlyMinor is the contract's amount per month, rounded like the clients do it.
func MonthlyMinor(c domain.Contract) int64 {
	div := func(a, b int64) int64 {
		if a < 0 {
			return (a - b/2) / b
		}
		return (a + b/2) / b
	}
	switch {
	case c.Interval == "quarterly":
		return div(c.AmountMinor, 3)
	case c.Interval == "yearly":
		return div(c.AmountMinor, 12)
	case c.Interval == "custom" && c.IntervalDays > 0:
		return div(c.AmountMinor*30, int64(c.IntervalDays))
	}
	return c.AmountMinor
}

// ContractCounts reports a contract that belongs in totals: active, still running and
// confirmed (by hand or with high confidence).
func ContractCounts(c domain.Contract, now time.Time) bool {
	return c.Status == "active" && !ContractLapsed(c, now) && (c.DetectionSource == "manual" || c.ConfidenceScore >= 80)
}
