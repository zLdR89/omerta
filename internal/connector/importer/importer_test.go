package importer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestParseCSVGermanAndEnglish(t *testing.T) {
	// Synthetic German CSV using allowlisted synthetic IBAN only.
	csvData := strings.Join([]string{
		"Buchungstag;Wertstellung;Begünstigter/Auftraggeber;IBAN;Verwendungszweck;Betrag;Währung",
		"15.01.2026;15.01.2026;Synthetic Groceries GmbH;DE89370400440532013000;Wocheneinkauf;-64,35;EUR",
		"01.01.2026;01.01.2026;Demo Employer AG;DE00000000000000000000;Gehalt Jan;3.450,00;EUR",
	}, "\n")

	res, err := ParseCSV(strings.NewReader(csvData), CSVOptions{
		AccountExternalID: "csv-1",
		AccountName:       "Giro Synthetic",
		AccountIBAN:       "DE89370400440532013000",
		DefaultCurrency:   "EUR",
	})
	if err != nil {
		t.Fatalf("ParseCSV: %v", err)
	}
	if len(res.Accounts) != 1 || len(res.Transactions) != 2 {
		t.Fatalf("unexpected counts: accounts=%d txs=%d", len(res.Accounts), len(res.Transactions))
	}
	if res.Transactions[0].AmountMinor != -6435 {
		t.Fatalf("expected -6435 minor units, got %d", res.Transactions[0].AmountMinor)
	}
	if res.Transactions[1].AmountMinor != 345000 {
		t.Fatalf("expected 345000 minor units, got %d", res.Transactions[1].AmountMinor)
	}
}

func TestParseFinanzguruXLSXSynthetic(t *testing.T) {
	// Build a synthetic Finanzguru-formatted .xlsx in memory (never committed to git).
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)

	headers := []string{
		"Buchungstag", "Referenzkonto", "IBAN Referenzkonto",
		"Betrag", "Währung", "Begünstigter/Auftraggeber",
		"IBAN Begünstigter/Auftraggeber", "Verwendungszweck",
		"Analyse-Hauptkategorie", "Analyse-Vertrag",
	}
	for col, h := range headers {
		cellRef, _ := excelize.CoordinatesToCellName(col+1, 1)
		_ = f.SetCellValue(sheet, cellRef, h)
	}

	rows := [][]string{
		{
			"10.01.2026", "Demo Giro", "DE89370400440532013000",
			"-14,99", "EUR", "Synthetic Stream Plus",
			"DE00000000000000000000", "Abo Januar",
			"Subscriptions", "Stream Plus",
		},
		{
			"12.01.2026", "Demo Savings", "XX00000000000000000000",
			"500,00", "EUR", "Own Transfer",
			"DE89370400440532013000", "Sparrate",
			"Transfer", "",
		},
	}
	for rIdx, row := range rows {
		for cIdx, val := range row {
			cellRef, _ := excelize.CoordinatesToCellName(cIdx+1, rIdx+2)
			_ = f.SetCellValue(sheet, cellRef, val)
		}
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("excelize write: %v", err)
	}

	parsed, err := ParseFinanzguruXLSX(&buf, "EUR")
	if err != nil {
		t.Fatalf("ParseFinanzguruXLSX: %v", err)
	}
	if len(parsed.SyncResult.Accounts) != 2 {
		t.Fatalf("expected 2 accounts, got %d", len(parsed.SyncResult.Accounts))
	}
	if len(parsed.SyncResult.Transactions) != 2 {
		t.Fatalf("expected 2 transactions, got %d", len(parsed.SyncResult.Transactions))
	}
	if parsed.SyncResult.Transactions[0].AmountMinor != -1499 {
		t.Fatalf("expected -1499, got %d", parsed.SyncResult.Transactions[0].AmountMinor)
	}
	if parsed.SyncResult.Transactions[1].AmountMinor != 50000 {
		t.Fatalf("expected 50000, got %d", parsed.SyncResult.Transactions[1].AmountMinor)
	}
	if parsed.CategoryHints["synthetic stream plus"] != "Subscriptions" {
		t.Fatalf("expected category hint Subscriptions, got %+v", parsed.CategoryHints)
	}
	if parsed.ContractHints["synthetic stream plus"] != "Stream Plus" {
		t.Fatalf("expected contract hint Stream Plus, got %+v", parsed.ContractHints)
	}
}

func TestPayPalEmailIdentityInImporters(t *testing.T) {
	csvData := "Date,Counterparty,Amount,Currency\n2026-02-01,Online Shop,-24.90,EUR\n"
	csvRes, err := ParseCSV(strings.NewReader(csvData), CSVOptions{
		AccountExternalID: "pp-csv",
		AccountName:       "PayPal (Demo@Omerta.Local)",
		DefaultCurrency:   "EUR",
	})
	if err != nil {
		t.Fatalf("ParseCSV PayPal: %v", err)
	}
	if csvRes.Accounts[0].IBAN != "" || csvRes.Accounts[0].Identity != "email:demo@omerta.local" {
		t.Fatalf("unexpected CSV PayPal account identity: %+v", csvRes.Accounts[0])
	}

	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	headers := []string{"Buchungstag", "Referenzkonto", "IBAN Referenzkonto", "Betrag", "Währung", "Begünstigter/Auftraggeber"}
	for col, h := range headers {
		ref, _ := excelize.CoordinatesToCellName(col+1, 1)
		_ = f.SetCellValue(sheet, ref, h)
	}
	rows := [][]string{
		{"05.02.2026", "PayPal", "demo@omerta.local", "-12,50", "EUR", "Synthetic Merchant"},
		{"06.02.2026", "PayPal (second@omerta.local)", "", "-5,00", "EUR", "Synthetic Cafe"},
	}
	for rIdx, row := range rows {
		for cIdx, val := range row {
			ref, _ := excelize.CoordinatesToCellName(cIdx+1, rIdx+2)
			_ = f.SetCellValue(sheet, ref, val)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("excelize write: %v", err)
	}
	parsed, err := ParseFinanzguruXLSX(&buf, "EUR")
	if err != nil {
		t.Fatalf("ParseFinanzguruXLSX PayPal: %v", err)
	}
	if len(parsed.SyncResult.Accounts) != 2 {
		t.Fatalf("expected 2 PayPal accounts, got %d", len(parsed.SyncResult.Accounts))
	}
	if parsed.SyncResult.Accounts[0].IBAN != "" || parsed.SyncResult.Accounts[0].Identity != "email:demo@omerta.local" {
		t.Fatalf("expected email identity from IBAN column, got %+v", parsed.SyncResult.Accounts[0])
	}
	if parsed.SyncResult.Accounts[1].IBAN != "" || parsed.SyncResult.Accounts[1].Identity != "email:second@omerta.local" {
		t.Fatalf("expected email identity from account label, got %+v", parsed.SyncResult.Accounts[1])
	}
}
