package api

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/domain"
)

// handleExportTransactionsCSV streams filtered workspace transactions as RFC-4180 UTF-8 CSV
// using exact int64 minor-unit formatting (zero floats) and spreadsheet formula-injection protection.
func (s *Server) handleExportTransactionsCSV(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	ws, err := s.store.GetWorkspace(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusNotFound, "workspace not found")
		return
	}

	q := r.URL.Query()
	filter := domain.TransactionFilter{
		WorkspaceID:             wsID,
		AccountID:               q.Get("account_id"),
		CategoryID:              q.Get("category_id"),
		ContractID:              q.Get("contract_id"),
		PersonID:                strings.TrimSpace(q.Get("person_id")),
		Search:                  q.Get("search"),
		Status:                  q.Get("status"),
		ExcludeInternalTransfer: q.Get("exclude_transfers") == "true",
		Unlimited:               true,
	}
	if v := q.Get("from"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			filter.FromDate = &t
		}
	}
	if v := q.Get("to"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			end := t.Add(24*time.Hour - time.Nanosecond)
			filter.ToDate = &end
		}
	}

	txs, err := s.store.ListTransactions(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load transactions for export")
		return
	}
	accts, _ := s.store.ListAccounts(r.Context(), wsID)
	cats, _ := s.store.ListCategories(r.Context(), wsID)
	persons, _ := s.store.ListPersons(r.Context(), wsID)

	acctNames := make(map[string]string, len(accts))
	for _, a := range accts {
		acctNames[a.ID] = a.Name
	}
	catNames := make(map[string]string, len(cats))
	for _, c := range cats {
		catNames[c.ID] = c.Name
	}
	personNames := make(map[string]string, len(persons))
	for _, p := range persons {
		personNames[p.ID] = p.Name
	}

	var buf bytes.Buffer
	// UTF-8 BOM improves Excel compatibility for Umlauts / special characters.
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	cw := csv.NewWriter(&buf)
	if strings.EqualFold(strings.TrimSpace(q.Get("delimiter")), "semicolon") {
		cw.Comma = ';'
	}

	header := []string{
		"booking_date",
		"value_date",
		"account",
		"amount",
		"amount_minor",
		"currency",
		"counterparty",
		"counterparty_iban_masked",
		"remittance_info",
		"category",
		"person",
		"status",
		"is_internal_transfer",
	}
	if err := cw.Write(header); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to encode csv header")
		return
	}

	for _, tx := range txs {
		valDate := ""
		if tx.ValueDate != nil {
			valDate = tx.ValueDate.UTC().Format("2006-01-02")
		}
		catName := ""
		if tx.CategoryID != nil {
			catName = catNames[*tx.CategoryID]
		}
		personName := ""
		if tx.PersonID != nil {
			personName = personNames[*tx.PersonID]
		}

		row := []string{
			tx.BookingDate.UTC().Format("2006-01-02"),
			valDate,
			sanitizeCSVCell(acctNames[tx.AccountID]),
			formatMinorDecimal(tx.AmountMinor, tx.Currency),
			strconv.FormatInt(tx.AmountMinor, 10),
			strings.ToUpper(tx.Currency),
			sanitizeCSVCell(tx.CounterpartyName),
			sanitizeCSVCell(tx.CounterpartyIBANMasked),
			sanitizeCSVCell(tx.RemittanceInfo),
			sanitizeCSVCell(catName),
			sanitizeCSVCell(personName),
			sanitizeCSVCell(tx.Status),
			strconv.FormatBool(tx.IsInternalTransfer),
		}
		if err := cw.Write(row); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to encode csv row")
			return
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to finalize csv export")
		return
	}

	filename := fmt.Sprintf("omerta-%s-transactions-%s.csv", slugifyFilename(ws.Name), time.Now().UTC().Format("2006-01-02"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

// handleExportWorkspaceBackupJSON exports a portable, strictly secret-free JSON snapshot
// of all domain records in the workspace for zero lock-in portability and backups.
func (s *Server) handleExportWorkspaceBackupJSON(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p == nil || p.Kind != "session" {
		writeError(w, http.StatusForbidden, "workspace backup export requires user session")
		return
	}

	wsID := r.PathValue("workspaceId")
	ws, err := s.store.GetWorkspace(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusNotFound, "workspace not found")
		return
	}

	persons, err := s.store.ListPersons(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export persons")
		return
	}
	categories, err := s.store.ListCategories(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export categories")
		return
	}
	accounts, err := s.store.ListAccounts(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export accounts")
		return
	}
	transactions, err := s.store.ListTransactions(r.Context(), domain.TransactionFilter{
		WorkspaceID: wsID,
		Unlimited:   true,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export transactions")
		return
	}
	rules, err := s.store.ListRules(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export rules")
		return
	}
	contracts, err := s.store.ListContracts(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export contracts")
		return
	}
	budgets, err := s.store.ListBudgets(r.Context(), wsID, "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export budgets")
		return
	}
	securities, err := s.store.ListSecurities(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export securities")
		return
	}
	holdings, err := s.store.ListHoldingDetails(r.Context(), wsID, "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export holdings")
		return
	}

	// Ensure empty slices serialize as [] rather than null.
	if persons == nil {
		persons = []domain.Person{}
	}
	if categories == nil {
		categories = []domain.Category{}
	}
	if accounts == nil {
		accounts = []domain.Account{}
	}
	if transactions == nil {
		transactions = []domain.Transaction{}
	}
	if rules == nil {
		rules = []domain.Rule{}
	}
	if contracts == nil {
		contracts = []domain.Contract{}
	}
	if budgets == nil {
		budgets = []domain.Budget{}
	}
	if securities == nil {
		securities = []domain.Security{}
	}
	if holdings == nil {
		holdings = []domain.HoldingDetail{}
	}

	ver := s.sysInfo.Version
	if ver == "" {
		ver = "dev"
	}

	payload := map[string]any{
		"export_version": "1.0",
		"exported_at":    time.Now().UTC().Format(time.RFC3339),
		"omerta_version": ver,
		"workspace":      ws,
		"persons":        persons,
		"categories":     categories,
		"accounts":       accounts,
		"transactions":   transactions,
		"rules":          rules,
		"contracts":      contracts,
		"budgets":        budgets,
		"securities":     securities,
		"holdings":       holdings,
	}

	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to serialize workspace backup")
		return
	}

	filename := fmt.Sprintf("omerta-%s-backup-%s.json", slugifyFilename(ws.Name), time.Now().UTC().Format("2006-01-02"))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(encoded)
}

// sanitizeCSVCell mitigates spreadsheet CSV formula injection (OWASP) on untrusted text columns.
func sanitizeCSVCell(s string) string {
	trimmed := strings.TrimLeft(s, " ")
	if trimmed == "" {
		return s
	}
	switch trimmed[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	default:
		return s
	}
}

// formatMinorDecimal formats exact int64 minor units as a plain decimal string (no currency suffix, zero floats).
func formatMinorDecimal(amountMinor int64, currency string) string {
	dec := domain.CurrencyDecimals(currency)
	sign := ""
	val := amountMinor
	if val < 0 {
		sign = "-"
		if val == math.MinInt64 {
			return strconv.FormatInt(amountMinor, 10)
		}
		val = -val
	}
	if dec == 0 {
		return sign + strconv.FormatInt(val, 10)
	}
	scale := int64(1)
	for i := 0; i < dec; i++ {
		scale *= 10
	}
	major := val / scale
	minor := val % scale
	return fmt.Sprintf("%s%d.%0*d", sign, major, dec, minor)
}

func slugifyFilename(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	prevDash := false
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "workspace"
	}
	return out
}
