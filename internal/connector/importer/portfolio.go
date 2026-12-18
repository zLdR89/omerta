package importer

import (
	"encoding/csv"
	"errors"
	"io"
	"strings"

	"github.com/zLdR89/omerta/internal/domain"
)

// PortfolioRow represents a normalized security holding parsed from a brokerage/Trade Republic CSV.
// Strictly exact int64 micro-shares and int64 minor units (zero floating point).
type PortfolioRow struct {
	ISIN             string
	Ticker           string
	Name             string
	AssetClass       string
	Currency         string
	QuantityMicros   int64
	AvgCostMinor     int64
	LastPriceMinor   int64
	MarketValueMinor int64
}

// ParsePortfolioCSV parses Trade Republic or generic brokerage CSV exports into exact integer positions.
func ParsePortfolioCSV(r io.Reader, defaultCurrency string) ([]PortfolioRow, error) {
	if strings.TrimSpace(defaultCurrency) == "" {
		defaultCurrency = "EUR"
	}
	curDefault, err := domain.NormalizeCurrency(defaultCurrency)
	if err != nil {
		curDefault = "EUR"
	}

	rawBytes, err := io.ReadAll(io.LimitReader(r, 15<<20))
	if err != nil {
		return nil, err
	}
	content := strings.TrimPrefix(string(rawBytes), "\uFEFF")
	if strings.TrimSpace(content) == "" {
		return nil, errors.New("portfolio CSV is empty")
	}

	firstLine := strings.SplitN(content, "\n", 2)[0]
	sep := ','
	if strings.Count(firstLine, ";") > strings.Count(firstLine, ",") {
		sep = ';'
	}

	cr := csv.NewReader(strings.NewReader(content))
	cr.Comma = sep
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true

	headers, err := cr.Read()
	if err != nil {
		return nil, err
	}
	col := make(map[string]int, len(headers))
	for i, h := range headers {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}

	findCol := func(names ...string) int {
		for _, n := range names {
			if idx, ok := col[n]; ok {
				return idx
			}
		}
		return -1
	}

	isinIdx := findCol("isin", "wkn/isin")
	nameIdx := findCol("name", "wertpapier", "security", "titel", "instrument", "asset")
	tickerIdx := findCol("ticker", "symbol")
	classIdx := findCol("asset_class", "asset class", "type", "typ", "kategorie")
	qtyIdx := findCol("shares", "quantity", "stück", "stueck", "anteile", "bestand", "qty")
	avgIdx := findCol("avg_cost", "avg cost", "buy-in", "buy_in", "einstandskurs", "kaufkurs")
	priceIdx := findCol("price", "last_price", "kurs", "aktueller kurs")
	valIdx := findCol("market_value", "market value", "value", "wert", "marktwert", "gesamtwert")
	curIdx := findCol("currency", "währung", "waehrung")

	if isinIdx < 0 && nameIdx < 0 {
		return nil, errors.New("portfolio CSV must include at least an ISIN or Name/Wertpapier column")
	}
	if qtyIdx < 0 {
		return nil, errors.New("portfolio CSV must include a Shares/Quantity/Stück column")
	}

	get := func(rec []string, idx int) string {
		if idx < 0 || idx >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[idx])
	}

	var rows []PortfolioRow
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			continue
		}
		qtyStr := get(rec, qtyIdx)
		if qtyStr == "" {
			continue
		}
		qtyMicros, err := domain.ParseMicroShares(qtyStr)
		if err != nil || qtyMicros <= 0 {
			continue
		}

		cur := curDefault
		if rawCur := get(rec, curIdx); rawCur != "" {
			if norm, cErr := domain.NormalizeCurrency(rawCur); cErr == nil {
				cur = norm
			}
		}

		isin := strings.ToUpper(get(rec, isinIdx))
		name := get(rec, nameIdx)
		if name == "" {
			name = isin
		}
		if isin == "" {
			isin = "MANUAL-" + strings.ToUpper(strings.ReplaceAll(name, " ", ""))
			if len(isin) > 20 {
				isin = isin[:20]
			}
		}

		var avgMinor, priceMinor, valMinor int64
		if s := get(rec, avgIdx); s != "" {
			avgMinor, _ = domain.ParseDecimalToMinor(s, cur)
		}
		if s := get(rec, priceIdx); s != "" {
			priceMinor, _ = domain.ParseDecimalToMinor(s, cur)
		}
		if s := get(rec, valIdx); s != "" {
			valMinor, _ = domain.ParseDecimalToMinor(s, cur)
		}
		if valMinor == 0 && priceMinor > 0 {
			valMinor = domain.MultiplyMicrosByMinor(qtyMicros, priceMinor)
		}

		assetClass := normalizeAssetClass(get(rec, classIdx))
		rows = append(rows, PortfolioRow{
			ISIN:             isin,
			Ticker:           strings.ToUpper(get(rec, tickerIdx)),
			Name:             name,
			AssetClass:       assetClass,
			Currency:         cur,
			QuantityMicros:   qtyMicros,
			AvgCostMinor:     avgMinor,
			LastPriceMinor:   priceMinor,
			MarketValueMinor: valMinor,
		})
	}
	if len(rows) == 0 {
		return nil, errors.New("no valid portfolio positions found in CSV")
	}
	return rows, nil
}

func normalizeAssetClass(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(s, "etf"):
		return "etf"
	case strings.Contains(s, "stock"), strings.Contains(s, "aktie"), strings.Contains(s, "equity"):
		return "stock"
	case strings.Contains(s, "bond"), strings.Contains(s, "anleihe"):
		return "bond"
	case strings.Contains(s, "fund"), strings.Contains(s, "fond"):
		return "fund"
	case strings.Contains(s, "crypto"), strings.Contains(s, "krypto"):
		return "crypto"
	default:
		return "etf"
	}
}
