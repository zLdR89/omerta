package fx

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/intel"
	"github.com/zLdR89/omerta/internal/store"
)

const (
	// DefaultECBDailyURL is the official European Central Bank daily reference exchange rate XML feed.
	DefaultECBDailyURL = "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml"
	// RateScale is 1_000_000 (1 EUR = rate_micros / 1_000_000 quote currency).
	RateScale int64 = domain.MicroSharesScale
)

// Service fetches and persists ECB reference FX rates and performs exact integer currency conversions.
type Service struct {
	store      *store.Store
	httpClient *http.Client
	ecbURL     string
}

// NewService constructs an FX service backed by store.
func NewService(st *store.Store, httpClient *http.Client) *Service {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &Service{
		store:      st,
		httpClient: httpClient,
		ecbURL:     DefaultECBDailyURL,
	}
}

// SetECBURL overrides the ECB feed URL (primarily for unit tests).
func (s *Service) SetECBURL(u string) {
	if strings.TrimSpace(u) != "" {
		s.ecbURL = strings.TrimSpace(u)
	}
}

// RefreshECB fetches the latest ECB daily XML reference rates and upserts them into fx_rates
// strictly as exact int64 micro-scaled integers (zero floating-point arithmetic).
func (s *Service) RefreshECB(ctx context.Context) ([]domain.FXRate, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.ecbURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/xml, text/xml")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch ECB FX feed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("ECB FX feed returned HTTP %d", resp.StatusCode)
	}

	rates, err := ParseECBDailyXML(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	for i := range rates {
		rates[i].UpdatedAt = now
		if err := s.store.UpsertFXRate(ctx, &rates[i]); err != nil {
			return nil, fmt.Errorf("save FX rate %s/%s: %w", rates[i].BaseCurrency, rates[i].QuoteCurrency, err)
		}
	}
	return rates, nil
}

// ParseECBDailyXML parses the official ECB eurofxref-daily.xml format using pure integer scaling.
func ParseECBDailyXML(r io.Reader) ([]domain.FXRate, error) {
	dec := xml.NewDecoder(r)
	var asOfDate string
	var rates []domain.FXRate

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("parse ECB XML: %w", err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "Cube" {
			continue
		}
		var timeAttr, curAttr, rateAttr string
		for _, a := range se.Attr {
			switch a.Name.Local {
			case "time":
				timeAttr = strings.TrimSpace(a.Value)
			case "currency":
				curAttr = strings.ToUpper(strings.TrimSpace(a.Value))
			case "rate":
				rateAttr = strings.TrimSpace(a.Value)
			}
		}
		if timeAttr != "" {
			asOfDate = timeAttr
		}
		if curAttr != "" && rateAttr != "" {
			normCur, err := domain.NormalizeCurrency(curAttr)
			if err != nil {
				continue
			}
			micros, err := domain.ParseMicroShares(rateAttr)
			if err != nil || micros <= 0 {
				return nil, fmt.Errorf("invalid ECB rate for %s (%q): %w", normCur, rateAttr, err)
			}
			rates = append(rates, domain.FXRate{
				BaseCurrency:  "EUR",
				QuoteCurrency: normCur,
				RateMicros:    micros,
				Source:        "ecb",
				AsOfDate:      asOfDate,
			})
		}
	}

	if len(rates) == 0 {
		return nil, errors.New("no exchange rates found in ECB XML payload")
	}
	if asOfDate == "" {
		asOfDate = time.Now().UTC().Format("2006-01-02")
		for i := range rates {
			rates[i].AsOfDate = asOfDate
		}
	}
	sort.Slice(rates, func(i, j int) bool {
		return rates[i].QuoteCurrency < rates[j].QuoteCurrency
	})
	return rates, nil
}

// ConvertMinor converts an exact int64 minor-unit amount from fromCur to toCur using cached EUR-base
// FX rates and exact big.Int half-up integer rounding (zero floating-point arithmetic).
// Returns (convertedMinor, ok).
func ConvertMinor(amountMinor int64, fromCur, toCur string, rates []domain.FXRate) (int64, bool) {
	from := strings.ToUpper(strings.TrimSpace(fromCur))
	to := strings.ToUpper(strings.TrimSpace(toCur))
	if from == "" {
		from = "EUR"
	}
	if to == "" {
		to = "EUR"
	}
	if from == to {
		return amountMinor, true
	}
	if amountMinor == 0 {
		return 0, true
	}

	eurRate := make(map[string]int64, len(rates)+1)
	eurRate["EUR"] = RateScale
	for _, r := range rates {
		if strings.EqualFold(r.BaseCurrency, "EUR") && r.RateMicros > 0 {
			eurRate[strings.ToUpper(strings.TrimSpace(r.QuoteCurrency))] = r.RateMicros
		}
	}

	fromRate, okFrom := eurRate[from]
	toRate, okTo := eurRate[to]
	if !okFrom || !okTo || fromRate <= 0 || toRate <= 0 {
		return 0, false
	}

	// Exact integer formula adjusting for currency minor decimals:
	//   convertedMinor = amountMinor * toRate * 10^dec(to) / (fromRate * 10^dec(from))
	num := big.NewInt(amountMinor)
	num.Mul(num, big.NewInt(toRate))
	num.Mul(num, pow10Big(domain.CurrencyDecimals(to)))

	den := big.NewInt(fromRate)
	den.Mul(den, pow10Big(domain.CurrencyDecimals(from)))

	return divRoundHalfUp(num, den), true
}

// ConsolidatedNetWorth represents multi-currency net worth converted into a single target currency
// strictly using exact int64 minor units (zero floating-point arithmetic).
type ConsolidatedNetWorth struct {
	TargetCurrency          string          `json:"target_currency"`
	CashBalanceMinor        int64           `json:"cash_balance_minor"`
	PortfolioMarketMinor    int64           `json:"portfolio_market_minor"`
	PortfolioCostBasisMinor int64           `json:"portfolio_cost_basis_minor"`
	PortfolioGainMinor      int64           `json:"portfolio_gain_minor"`
	PortfolioGainBps        int64           `json:"portfolio_gain_bps"`
	TotalNetWorthMinor      int64           `json:"total_net_worth_minor"`
	AccountsCount           int             `json:"accounts_count"`
	HoldingsCount           int             `json:"holdings_count"`
	AsOfDate                string          `json:"as_of_date,omitempty"`
	MissingCurrencies       []string        `json:"missing_currencies,omitempty"`
	RatesUsed               []domain.FXRate `json:"rates_used,omitempty"`
}

// ConsolidateNetWorth aggregates per-currency net worth entries into targetCurrency using cached ECB rates.
func ConsolidateNetWorth(entries []intel.CurrencyNetWorth, targetCurrency string, rates []domain.FXRate) ConsolidatedNetWorth {
	target := strings.ToUpper(strings.TrimSpace(targetCurrency))
	if target == "" {
		target = "EUR"
	}

	out := ConsolidatedNetWorth{
		TargetCurrency: target,
	}
	rateMap := make(map[string]domain.FXRate, len(rates))
	for _, r := range rates {
		if strings.EqualFold(r.BaseCurrency, "EUR") {
			rateMap[strings.ToUpper(strings.TrimSpace(r.QuoteCurrency))] = r
			if r.AsOfDate > out.AsOfDate {
				out.AsOfDate = r.AsOfDate
			}
		}
	}

	usedSet := map[string]bool{}
	missingSet := map[string]bool{}

	for _, e := range entries {
		cur := strings.ToUpper(strings.TrimSpace(e.Currency))
		cashConv, ok1 := ConvertMinor(e.CashBalanceMinor, cur, target, rates)
		mktConv, ok2 := ConvertMinor(e.PortfolioMarketMinor, cur, target, rates)
		costConv, ok3 := ConvertMinor(e.PortfolioCostBasisMinor, cur, target, rates)
		if !ok1 || !ok2 || !ok3 {
			missingSet[cur] = true
			continue
		}
		out.CashBalanceMinor += cashConv
		out.PortfolioMarketMinor += mktConv
		out.PortfolioCostBasisMinor += costConv
		out.AccountsCount += e.AccountsCount
		out.HoldingsCount += e.HoldingsCount

		if cur != target {
			if r, ok := rateMap[cur]; ok && !usedSet[cur] {
				usedSet[cur] = true
				out.RatesUsed = append(out.RatesUsed, r)
			}
			if target != "EUR" {
				if r, ok := rateMap[target]; ok && !usedSet[target] {
					usedSet[target] = true
					out.RatesUsed = append(out.RatesUsed, r)
				}
			}
		}
	}

	out.PortfolioGainMinor = out.PortfolioMarketMinor - out.PortfolioCostBasisMinor
	if out.PortfolioCostBasisMinor > 0 {
		out.PortfolioGainBps = (out.PortfolioGainMinor * 10000) / out.PortfolioCostBasisMinor
	}
	out.TotalNetWorthMinor = out.CashBalanceMinor + out.PortfolioMarketMinor

	for cur := range missingSet {
		out.MissingCurrencies = append(out.MissingCurrencies, cur)
	}
	sort.Strings(out.MissingCurrencies)
	sort.Slice(out.RatesUsed, func(i, j int) bool {
		return out.RatesUsed[i].QuoteCurrency < out.RatesUsed[j].QuoteCurrency
	})
	return out
}

func pow10Big(exp int) *big.Int {
	p := big.NewInt(1)
	ten := big.NewInt(10)
	for i := 0; i < exp; i++ {
		p.Mul(p, ten)
	}
	return p
}

func divRoundHalfUp(num, den *big.Int) int64 {
	if den.Sign() <= 0 {
		return 0
	}
	half := new(big.Int).Rsh(den, 1)
	adj := new(big.Int).Set(num)
	if adj.Sign() >= 0 {
		adj.Add(adj, half)
	} else {
		adj.Sub(adj, half)
	}
	return new(big.Int).Quo(adj, den).Int64()
}
