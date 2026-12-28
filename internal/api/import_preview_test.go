package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/zLdR89/omerta/internal/domain"
)

func finanzguruFile(t *testing.T, withCategory bool) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	rows := [][]any{
		{"Buchungstag", "Referenzkonto", "Betrag", "Währung", "Begünstigter/Auftraggeber", "Verwendungszweck", "Analyse-Hauptkategorie"},
		{"10.01.2026", "Sample Giro", "-14,99", "EUR", "Sample Shop", "Order 1", "Lebensmittel"},
		{"11.01.2026", "Sample Giro", "-3,50", "EUR", "Sample Cafe", "Coffee", "Sonstiges"},
		{"11.01.2026", "Sample Giro", "-3,50", "EUR", "Sample Cafe", "Coffee", "Sonstiges"},
	}
	for i, r := range rows {
		if !withCategory {
			r = r[:6]
		}
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := f.SetSheetRow(f.GetSheetName(0), cell, &r); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Importing a file again adds nothing, the preview says so before, and another workspace of the
// same person refuses the file instead of storing everything twice.
func TestFinanzguruImportNeverDoubles(t *testing.T) {
	ctx := context.Background()
	h, st, svc, _ := demoServer(t, false)
	u, stranger := newUser(t, st, "Owner"), newUser(t, st, "Stranger")
	workspace := func(owner, name string) string {
		t.Helper()
		ws := &domain.Workspace{Name: name, DefaultCurrency: "EUR"}
		if err := st.CreateWorkspace(ctx, ws, owner); err != nil {
			t.Fatal(err)
		}
		_ = st.SeedDefaultCategories(ctx, ws.ID)
		return ws.ID
	}
	first, second, foreign := workspace(u.ID, "First"), workspace(u.ID, "Second"), workspace(stranger.ID, "Foreign")
	post := func(user, ws, query string, file []byte) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+ws+"/imports/finanzguru-xlsx"+query, bytes.NewReader(file))
		req.AddCookie(sessionFor(t, svc, user))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body
	}
	count := func(ws string) int {
		t.Helper()
		l, err := st.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: ws, Unlimited: true, IncludeDuplicates: true})
		if err != nil {
			t.Fatal(err)
		}
		return len(l)
	}
	expect := func(step string, body map[string]any, added, known int) {
		t.Helper()
		if body["transactions_added"] != float64(added) || body["transactions_updated"] != float64(known) {
			t.Fatalf("%s: %v, want %d new and %d known", step, body, added, known)
		}
	}
	old, file := finanzguruFile(t, false), finanzguruFile(t, true)

	_, body := post(u.ID, first, "?dry_run=true", old)
	expect("first preview", body, 3, 0)
	if count(first) != 0 {
		t.Fatal("a preview stored bookings")
	}
	_, body = post(u.ID, first, "", old)
	expect("first import", body, 3, 0)

	_, body = post(u.ID, first, "?dry_run=true", file)
	expect("second preview", body, 0, 3)
	if body["categories_added"] != float64(1) {
		t.Fatalf("categories in the preview: %v, want 1", body["categories_added"])
	}
	_, body = post(u.ID, first, "", file)
	expect("second import", body, 0, 3)
	if count(first) != 3 {
		t.Fatalf("%d bookings after importing twice, want 3", count(first))
	}
	categorized := 0
	l, _ := st.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: first, Unlimited: true})
	for _, b := range l {
		if b.CategoryID != nil {
			categorized++
		}
	}
	if categorized != 1 {
		t.Fatalf("%d bookings with a category, want the 1 of the preview", categorized)
	}

	for _, q := range []string{"?dry_run=true", ""} {
		if code, _ := post(u.ID, second, q, file); code != http.StatusConflict {
			t.Fatalf("other workspace %q = %d, want 409", q, code)
		}
	}
	if count(second) != 0 {
		t.Fatal("the other workspace got bookings")
	}
	// Someone else may import the same file and learns nothing about the first import.
	if code, body := post(stranger.ID, foreign, "", file); code != http.StatusOK {
		t.Fatalf("another person = %d %v", code, body)
	}

	// An account moved to the second workspace still belongs to the first one's import.
	accts, _ := st.ListAccounts(ctx, first)
	if _, err := st.DB().Exec("UPDATE accounts SET workspace_id = ? WHERE id = ?", second, accts[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec("UPDATE transactions SET workspace_id = ? WHERE account_id = ?", second, accts[0].ID); err != nil {
		t.Fatal(err)
	}
	_, body = post(u.ID, first, "", file)
	expect("after moving the account", body, 0, 3)
	if count(first)+count(second) != 3 {
		t.Fatalf("%d bookings after the move, want 3", count(first)+count(second))
	}
}
