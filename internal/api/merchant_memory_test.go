package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

// Categorizing one booking also categorizes the others of that merchant, without any AI.
func TestCategoryChoiceCountsForTheMerchant(t *testing.T) {
	ctx := context.Background()
	h, st, svc, sum := demoServer(t, false)
	ws := sum.PersonalWorkspaceID
	accts, _ := st.ListAccounts(ctx, ws)
	cats, _ := st.ListCategories(ctx, ws)
	add := func(hash, name string) string {
		t.Helper()
		b := &domain.Transaction{WorkspaceID: ws, AccountID: accts[0].ID, DedupHash: hash, BookingDate: time.Now().UTC(), AmountMinor: -700, Currency: "EUR", CounterpartyName: name, Status: "booked"}
		if _, err := st.UpsertTransaction(ctx, b); err != nil {
			t.Fatal(err)
		}
		return b.ID
	}
	first, second, third := add("m1", "Bakery Sample 01"), add("m2", "BAKERY SAMPLE 02"), add("m3", "Unrelated Sample")
	owner, err := st.ListMembers(ctx, ws)
	if err != nil || len(owner) == 0 {
		t.Fatal("no members", err)
	}
	cookie := sessionFor(t, svc, owner[0].UserID)
	rec := doCookieReq(h, http.MethodPatch, "/api/v1/workspaces/"+ws+"/transactions/"+first, cookie, `{"category_id":"`+cats[0].ID+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH = %d: %s", rec.Code, rec.Body)
	}
	if b, _ := st.GetTransaction(ctx, ws, second); b.CategoryID == nil || *b.CategoryID != cats[0].ID {
		t.Errorf("same merchant: category = %v", b.CategoryID)
	}
	if b, _ := st.GetTransaction(ctx, ws, third); b.CategoryID != nil {
		t.Error("another merchant got the category")
	}
}
