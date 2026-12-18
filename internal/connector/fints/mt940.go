package fints

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/domain"
)

// MT940Statement represents a parsed read-only MT940 statement strictly in int64 minor units.
type MT940Statement struct {
	AccountID        string
	Currency         string
	ClosingBalance   int64
	ClosingDate      *time.Time
	Transactions     []connector.TransactionSnapshot
}

var (
	reBalance = regexp.MustCompile(`^([CD])(\d{6})([A-Z]{3})([0-9,]+)$`)
	reTx61    = regexp.MustCompile(`^(\d{6})(\d{4})?(RC|RD|C|D)[A-Z]?([0-9,]+)([A-Z0-9]{4})(.+)?$`)
)

// ParseMT940 parses a German FinTS/HBCI MT940 statement payload into normalized
// balances and transactions using exact int64 minor units (zero floating point).
func ParseMT940(raw string, accountExternalID string) (*MT940Statement, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	lines := strings.Split(normalized, "\n")

	type tagEntry struct {
		tag string
		val string
	}
	var entries []tagEntry
	for _, line := range lines {
		if strings.HasPrefix(line, ":") {
			second := strings.Index(line[1:], ":")
			if second > 0 && second <= 5 {
				tag := line[1 : 1+second]
				val := line[2+second:]
				entries = append(entries, tagEntry{tag: tag, val: val})
				continue
			}
		}
		if len(entries) > 0 && line != "-" && strings.TrimSpace(line) != "" {
			entries[len(entries)-1].val += line
		}
	}

	stmt := &MT940Statement{
		AccountID: accountExternalID,
		Currency:  "EUR",
	}

	var curTx *connector.TransactionSnapshot
	flushTx := func() {
		if curTx != nil {
			stmt.Transactions = append(stmt.Transactions, *curTx)
			curTx = nil
		}
	}

	for _, e := range entries {
		switch e.tag {
		case "25":
			if stmt.AccountID == "" {
				stmt.AccountID = strings.TrimSpace(e.val)
			}
		case "60F", "60M":
			if m := reBalance.FindStringSubmatch(strings.TrimSpace(e.val)); len(m) == 5 {
				stmt.Currency = m[3]
			}
		case "62F", "62M":
			if m := reBalance.FindStringSubmatch(strings.TrimSpace(e.val)); len(m) == 5 {
				stmt.Currency = m[3]
				minor, err := domain.ParseDecimalToMinor(m[4], stmt.Currency)
				if err == nil {
					if m[1] == "D" {
						minor = -minor
					}
					stmt.ClosingBalance = minor
				}
				if dt, err := parseYYMMDD(m[2]); err == nil {
					stmt.ClosingDate = &dt
				}
			}
		case "61":
			flushTx()
			m := reTx61.FindStringSubmatch(strings.TrimSpace(e.val))
			if len(m) < 6 {
				continue
			}
			valDate, err := parseYYMMDD(m[1])
			if err != nil {
				continue
			}
			bookingDate := valDate
			if m[2] != "" {
				if bd, bErr := parseMMDDWithYear(m[2], valDate.Year()); bErr == nil {
					bookingDate = bd
				}
			}
			minor, err := domain.ParseDecimalToMinor(m[4], stmt.Currency)
			if err != nil {
				continue
			}
			// D or RC -> negative outflow; C or RD -> positive inflow.
			if m[3] == "D" || m[3] == "RC" {
				minor = -minor
			}
			extRef := strings.TrimSpace(m[6])
			if idx := strings.Index(extRef, "//"); idx >= 0 {
				extRef = strings.TrimSpace(extRef[idx+2:])
			}
			if strings.EqualFold(extRef, "NONREF") {
				extRef = ""
			}
			vd := valDate
			curTx = &connector.TransactionSnapshot{
				AccountExternalID: stmt.AccountID,
				ExternalID:        extRef,
				BookingDate:       bookingDate,
				ValueDate:         &vd,
				AmountMinor:       minor,
				Currency:          stmt.Currency,
				Status:            "booked",
			}
		case "86":
			if curTx == nil {
				continue
			}
			cpName, cpIBAN, remit := parseMT940Field86(e.val)
			if cpName != "" {
				curTx.CounterpartyName = cpName
			}
			if cpIBAN != "" {
				curTx.CounterpartyIBAN = cpIBAN
			}
			if remit != "" {
				curTx.RemittanceInfo = remit
			}
		}
	}
	flushTx()

	if stmt.AccountID == "" {
		return nil, fmt.Errorf("MT940 statement missing account identifier (:25:)")
	}
	return stmt, nil
}

func parseYYMMDD(raw string) (time.Time, error) {
	if len(raw) != 6 {
		return time.Time{}, fmt.Errorf("invalid YYMMDD %q", raw)
	}
	t, err := time.Parse("060102", raw)
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

func parseMMDDWithYear(mmdd string, year int) (time.Time, error) {
	if len(mmdd) != 4 {
		return time.Time{}, fmt.Errorf("invalid MMDD %q", mmdd)
	}
	t, err := time.Parse("20060102", fmt.Sprintf("%04d%s", year, mmdd))
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

// parseMT940Field86 extracts structured German FinTS ?-delimited subfields:
// ?20..?29 = remittance info, ?31 = counterparty IBAN, ?32..?33 = counterparty name.
func parseMT940Field86(raw string) (counterpartyName, counterpartyIBAN, remittance string) {
	s := strings.TrimSpace(raw)
	if len(s) < 4 {
		return "", "", s
	}
	sepIdx := strings.IndexByte(s, '?')
	if sepIdx < 0 {
		return "", "", s
	}
	parts := strings.Split(s[sepIdx+1:], "?")
	var nameParts []string
	var remitParts []string
	for _, p := range parts {
		if len(p) < 2 {
			continue
		}
		code := p[:2]
		val := strings.TrimSpace(p[2:])
		if val == "" {
			continue
		}
		switch {
		case code >= "20" && code <= "29":
			remitParts = append(remitParts, val)
		case code == "31":
			counterpartyIBAN = strings.ReplaceAll(val, " ", "")
		case code == "32" || code == "33":
			nameParts = append(nameParts, val)
		}
	}
	return strings.TrimSpace(strings.Join(nameParts, " ")), counterpartyIBAN, strings.TrimSpace(strings.Join(remitParts, " "))
}
