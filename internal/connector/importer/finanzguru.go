package importer

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/domain"
)

// maxUnzippedXLSX stops small files that unpack to gigabytes.
const maxUnzippedXLSX = 256 << 20

// FinanzguruResult wraps the normalized SyncResult plus optional category/contract hints
// extracted from Finanzguru's analysis columns.
type FinanzguruResult struct {
	SyncResult    *connector.SyncResult
	CategoryHints map[string]string // key: DedupHash hint or external row key -> category name
	ContractHints map[string]string // key: counterparty -> contract name
}

// ParseFinanzguruXLSX parses a Finanzguru .xlsx export workbook into normalized
// accounts and transactions using exact int64 minor units (never float64).
func ParseFinanzguruXLSX(r io.Reader, defaultCurrency string) (*FinanzguruResult, error) {
	data, err := io.ReadAll(io.LimitReader(r, 50<<20))
	if err != nil {
		return nil, fmt.Errorf("read xlsx: %w", err)
	}
	opts := excelize.Options{UnzipSizeLimit: maxUnzippedXLSX}
	// excelize unpacks large sheets to temporary files and leaves them behind when it
	// refuses a workbook, so they get their own directory. Without a writable one,
	// small workbooks still work in memory.
	if dir, err := os.MkdirTemp("", "omerta-xlsx-"); err == nil {
		defer os.RemoveAll(dir)
		opts.TmpDir = dir
	}
	f, err := excelize.OpenReader(bytes.NewReader(data), opts)
	if err != nil {
		return nil, fmt.Errorf("open finanzguru xlsx: %w", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, errors.New("xlsx workbook contains no sheets")
	}

	rows, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, fmt.Errorf("read sheet %q: %w", sheets[0], err)
	}
	if len(rows) < 2 {
		return nil, errors.New("finanzguru xlsx sheet contains no transaction rows")
	}

	headerIdx := findHeaderRow(rows)
	colMap := buildColumnIndex(rows[headerIdx])

	dateCol, hasDate := firstCol(colMap, "buchungstag", "buchungsdatum", "booking_date", "date", "datum")
	amtCol, hasAmt := firstCol(colMap, "betrag", "amount", "umsatz")
	if !hasDate || !hasAmt {
		return nil, errors.New("finanzguru xlsx missing required Buchungstag/Betrag columns")
	}

	acctNameCol, _ := firstCol(colMap, "referenzkonto", "name referenzkonto", "account", "konto")
	acctIBANCol, _ := firstCol(colMap, "iban referenzkonto", "account_iban", "konto iban")
	curCol, _ := firstCol(colMap, "währung", "waehrung", "currency")
	cpCol, _ := firstCol(colMap, "begünstigter/auftraggeber", "beguenstigter/auftraggeber", "begünstigter", "counterparty", "name")
	cpIBANCol, _ := firstCol(colMap, "iban begünstigter/auftraggeber", "iban beguenstigter/auftraggeber", "counterparty_iban", "iban")
	remCol, _ := firstCol(colMap, "verwendungszweck", "remittance_info", "purpose", "description")
	catCol, _ := firstCol(colMap, "analyse-hauptkategorie", "hauptkategorie", "kategorie", "category")
	subCatCol, _ := firstCol(colMap, "analyse-unterkategorie", "unterkategorie")
	contractCol, _ := firstCol(colMap, "analyse-vertrag", "vertrag", "contract")

	curDefault := strings.ToUpper(strings.TrimSpace(defaultCurrency))
	if curDefault == "" {
		curDefault = "EUR"
	}

	syncRes := &connector.SyncResult{}
	seenAccounts := make(map[string]bool)
	catHints := make(map[string]string)
	contractHints := make(map[string]string)

	for i := headerIdx + 1; i < len(rows); i++ {
		row := rows[i]
		dateStr := cell(row, dateCol)
		amtStr := cell(row, amtCol)
		if dateStr == "" && amtStr == "" {
			continue
		}

		bookingDate, err := parseExcelOrStringDate(dateStr)
		if err != nil {
			return nil, fmt.Errorf("xlsx row %d invalid date %q: %w", i+1, dateStr, err)
		}

		cur := curDefault
		if c := strings.ToUpper(cell(row, curCol)); len(c) == 3 {
			cur = c
		}

		amtMinor, err := domain.ParseDecimalToMinor(amtStr, cur)
		if err != nil {
			return nil, fmt.Errorf("xlsx row %d invalid amount %q: %w", i+1, amtStr, err)
		}

		acctName := cell(row, acctNameCol)
		acctIBAN := cell(row, acctIBANCol)
		if acctName == "" {
			acctName = "Finanzguru Imported Account"
		}
		acctExt := "fg:" + strings.ToLower(strings.TrimSpace(acctName))
		if acctIBAN != "" {
			acctExt = "fg:" + strings.ToUpper(strings.ReplaceAll(acctIBAN, " ", ""))
		}

		if !seenAccounts[acctExt] {
			seenAccounts[acctExt] = true
			// Exports without an IBAN column put the raw IBAN or card number into the account
			// label: recognise it (so merge suggestions find the bank account) and never keep
			// the full number as display name. The external ID above stays label-based.
			name, iban := acctName, acctIBAN
			identity := ""
			if iban != "" {
				if email := crypto.ExtractEmail(iban); email != "" {
					identity = "email:" + email
					iban = ""
				}
			}
			acctType := "checking"
			if iban == "" {
				name, iban = crypto.AccountLabelIdentity(acctName)
				if identity == "" {
					if email := crypto.ExtractEmail(acctName); email != "" {
						identity = "email:" + email
					} else if last4 := crypto.ExtractMaskedCardLast4(name); last4 != "" {
						identity = "card_last4:" + last4
						acctType = "credit_card"
					}
				}
			}
			syncRes.Accounts = append(syncRes.Accounts, connector.AccountSnapshot{
				ExternalID:  acctExt,
				Name:        name,
				IBAN:        iban,
				Identity:    identity,
				AccountType: acctType,
				Currency:    cur,
			})
		}

		cpName := cell(row, cpCol)
		txSnap := connector.TransactionSnapshot{
			AccountExternalID: acctExt,
			BookingDate:       bookingDate,
			AmountMinor:       amtMinor,
			Currency:          cur,
			CounterpartyName:  cpName,
			CounterpartyIBAN:  cell(row, cpIBANCol),
			RemittanceInfo:    cell(row, remCol),
			Status:            "booked",
			// An unmapped name still counts when the workspace has a category of that name.
			CategoryName: cmp.Or(finanzguruCategory(cell(row, subCatCol), cell(row, catCol)), cell(row, catCol)),
		}
		syncRes.Transactions = append(syncRes.Transactions, txSnap)

		if cat := cell(row, catCol); cat != "" && cpName != "" {
			catHints[strings.ToLower(cpName)] = cat
		}
		if ctr := cell(row, contractCol); ctr != "" && cpName != "" {
			contractHints[strings.ToLower(cpName)] = ctr
		}
	}

	return &FinanzguruResult{
		SyncResult:    syncRes,
		CategoryHints: catHints,
		ContractHints: contractHints,
	}, nil
}

func parseExcelOrStringDate(raw string) (time.Time, error) {
	if t, err := parseFlexibleDate(raw); err == nil {
		return t, nil
	}
	// Handle Excel serial date integers (days since 1899-12-30) purely via integer arithmetic.
	s := strings.TrimSpace(raw)
	if dot := strings.IndexByte(s, '.'); dot > 0 {
		s = s[:dot]
	}
	if days, err := strconv.Atoi(s); err == nil && days > 20000 && days < 80000 {
		base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
		return base.AddDate(0, 0, days), nil
	}
	return time.Time{}, fmt.Errorf("unrecognized excel date %q", raw)
}
