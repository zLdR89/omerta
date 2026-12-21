package importer

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/domain"
)

// CSVOptions customizes generic CSV transaction imports.
type CSVOptions struct {
	AccountExternalID string
	AccountName       string
	AccountIBAN       string
	DefaultCurrency   string
	Delimiter         rune // 0 = auto-detect (';' or ',')
}

// ParseCSV parses a generic bank CSV export (German or English headers, ';' or ',' delimiter)
// into a normalized connector.SyncResult using exact int64 minor-unit parsing.
func ParseCSV(r io.Reader, opts CSVOptions) (*connector.SyncResult, error) {
	raw, err := io.ReadAll(io.LimitReader(r, 50<<20))
	if err != nil {
		return nil, fmt.Errorf("read csv: %w", err)
	}
	// Strip UTF-8 BOM if present.
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, errors.New("csv input is empty")
	}

	delim := opts.Delimiter
	if delim == 0 {
		delim = detectDelimiter(raw)
	}

	cr := csv.NewReader(bytes.NewReader(raw))
	cr.Comma = delim
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true

	records, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse csv: %w", err)
	}
	if len(records) < 2 {
		return nil, errors.New("csv must contain a header row and at least one transaction row")
	}

	headerIdx := findHeaderRow(records)
	colMap := buildColumnIndex(records[headerIdx])

	dateCol, hasDate := firstCol(colMap, "booking_date", "buchungstag", "buchungsdatum", "date", "datum", "valutadatum")
	amtCol, hasAmt := firstCol(colMap, "amount", "betrag", "umsatz", "value")
	if !hasDate || !hasAmt {
		return nil, errors.New("csv header must include date (Buchungstag/Date) and amount (Betrag/Amount) columns")
	}

	valDateCol, _ := firstCol(colMap, "value_date", "wertstellung", "valutadatum", "valuta")
	curCol, _ := firstCol(colMap, "currency", "waehrung", "währung", "curr")
	cpCol, _ := firstCol(colMap, "counterparty", "counterparty_name", "beguenstigter", "begünstigter", "beguenstigter/auftraggeber", "begünstigter/auftraggeber", "empfaenger", "empfänger", "auftraggeber", "name", "merchant", "payee")
	cpIBANCol, _ := firstCol(colMap, "counterparty_iban", "iban", "kontonummer/iban", "iban beguenstigter", "iban begünstigter/auftraggeber")
	remCol, _ := firstCol(colMap, "remittance", "remittance_info", "verwendungszweck", "description", "memo", "purpose", "buchungstext")
	extCol, _ := firstCol(colMap, "external_id", "id", "transaction_id", "referenz")

	curDefault := strings.ToUpper(strings.TrimSpace(opts.DefaultCurrency))
	if curDefault == "" {
		curDefault = "EUR"
	}
	acctExt := strings.TrimSpace(opts.AccountExternalID)
	if acctExt == "" {
		acctExt = "csv-import-default"
	}
	acctName := strings.TrimSpace(opts.AccountName)
	if acctName == "" {
		acctName = "Imported Account"
	}

	acctIBAN := strings.TrimSpace(opts.AccountIBAN)
	acctIdentity := ""
	if email := crypto.ExtractEmail(acctIBAN); email != "" {
		acctIdentity = "email:" + email
		acctIBAN = ""
	} else if acctIBAN == "" {
		if email := crypto.ExtractEmail(acctName); email != "" {
			acctIdentity = "email:" + email
		}
	}

	res := &connector.SyncResult{
		Accounts: []connector.AccountSnapshot{{
			ExternalID:  acctExt,
			Name:        acctName,
			IBAN:        acctIBAN,
			Identity:    acctIdentity,
			AccountType: "checking",
			Currency:    curDefault,
		}},
	}

	for i := headerIdx + 1; i < len(records); i++ {
		row := records[i]
		dateStr := cell(row, dateCol)
		amtStr := cell(row, amtCol)
		if dateStr == "" && amtStr == "" {
			continue
		}

		bookingDate, err := parseFlexibleDate(dateStr)
		if err != nil {
			return nil, fmt.Errorf("csv row %d invalid date %q: %w", i+1, dateStr, err)
		}

		cur := curDefault
		if c := strings.ToUpper(cell(row, curCol)); len(c) == 3 {
			cur = c
		}

		amtMinor, err := domain.ParseDecimalToMinor(amtStr, cur)
		if err != nil {
			return nil, fmt.Errorf("csv row %d invalid amount %q: %w", i+1, amtStr, err)
		}

		var valDate *time.Time
		if vs := cell(row, valDateCol); vs != "" {
			if vt, err := parseFlexibleDate(vs); err == nil {
				valDate = &vt
			}
		}

		res.Transactions = append(res.Transactions, connector.TransactionSnapshot{
			AccountExternalID: acctExt,
			ExternalID:        cell(row, extCol),
			BookingDate:       bookingDate,
			ValueDate:         valDate,
			AmountMinor:       amtMinor,
			Currency:          cur,
			CounterpartyName:  cell(row, cpCol),
			CounterpartyIBAN:  cell(row, cpIBANCol),
			RemittanceInfo:    cell(row, remCol),
			Status:            "booked",
		})
	}

	return res, nil
}

func detectDelimiter(raw []byte) rune {
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if strings.Count(line, ";") >= strings.Count(line, ",") && strings.Count(line, ";") > 0 {
			return ';'
		}
		return ','
	}
	return ','
}

func findHeaderRow(records [][]string) int {
	for i := 0; i < len(records) && i < 10; i++ {
		m := buildColumnIndex(records[i])
		_, hasDate := firstCol(m, "booking_date", "buchungstag", "buchungsdatum", "date", "datum")
		_, hasAmt := firstCol(m, "amount", "betrag", "umsatz")
		if hasDate && hasAmt {
			return i
		}
	}
	return 0
}

func buildColumnIndex(header []string) map[string]int {
	m := make(map[string]int, len(header))
	for idx, h := range header {
		key := normalizeHeader(h)
		if key != "" {
			if _, exists := m[key]; !exists {
				m[key] = idx
			}
		}
	}
	return m
}

func normalizeHeader(h string) string {
	s := strings.ToLower(strings.TrimSpace(h))
	s = strings.Trim(s, `"`)
	return s
}

func firstCol(m map[string]int, names ...string) (int, bool) {
	for _, n := range names {
		if idx, ok := m[n]; ok {
			return idx, true
		}
	}
	return -1, false
}

func cell(row []string, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

func parseFlexibleDate(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	layouts := []string{
		"2006-01-02",
		"02.01.2006",
		"2.1.2006",
		"02.01.06",
		"02/01/2006",
		"2006/01/02",
		"01/02/2006",
		time.RFC3339,
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized date format %q", raw)
}
