package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/intel"
)

// From the list of open merchants over a suggestion to categorized bookings.
func TestOpenMerchants(t *testing.T) {
	ctx := context.Background()
	e, _ := newMembersEnvServer(t)
	acct := &domain.Account{WorkspaceID: e.ws, Name: "Giro", Currency: "EUR"}
	conn := &domain.Connection{WorkspaceID: e.ws, Provider: "manual_import", Name: "Test", Status: "active"}
	if err := e.st.CreateConnection(ctx, conn); err != nil {
		t.Fatal(err)
	}
	acct.ConnectionID = conn.ID
	if err := e.st.UpsertAccount(ctx, acct); err != nil {
		t.Fatal(err)
	}
	n := 0
	add := func(name string, amount int64) string {
		t.Helper()
		n++
		b := &domain.Transaction{WorkspaceID: e.ws, AccountID: acct.ID, DedupHash: fmt.Sprint("h", n), AmountMinor: amount, Currency: "EUR",
			BookingDate: time.Date(2026, 1, n, 0, 0, 0, 0, time.UTC), CounterpartyName: name, Status: "booked"}
		if _, err := e.st.UpsertTransaction(ctx, b); err != nil {
			t.Fatal(err)
		}
		return b.ID
	}
	first := add("Sample Kiosk 01", -300)
	latest := add("SAMPLE KIOSK 02", -400)
	add("Erika Mustermann", -5000)
	add("PayPal", -100)
	rewe := add("REWE Markt 5", -2000)
	if _, err := intel.Categorize(ctx, e.st, e.ws); err != nil {
		t.Fatal(err)
	}
	category := func(id string) string {
		t.Helper()
		b, err := e.st.GetTransaction(ctx, e.ws, id)
		if err != nil {
			t.Fatal(err)
		}
		if b.CategoryID == nil {
			return ""
		}
		cats, _ := e.st.ListCategories(ctx, e.ws)
		for _, c := range cats {
			if c.ID == *b.CategoryID {
				return c.Name
			}
		}
		return "?"
	}
	if got := category(rewe); got != "Groceries" {
		t.Errorf("known brand: category %q", got)
	}

	base := "/workspaces/" + e.ws + "/merchants"
	list := func() ([]any, map[string]any) {
		t.Helper()
		out := e.want(200, "GET", base+"/uncategorized", nil, e.owner)
		return out["merchants"].([]any), out
	}
	ms, out := list()
	if len(ms) != 2 || out["unnamed_bookings"] != float64(1) {
		t.Fatalf("list = %v", out)
	}
	kiosk, person := ms[0].(map[string]any), ms[1].(map[string]any)
	if kiosk["bookings"] != float64(2) || kiosk["transaction_id"] != latest || person["ai_withheld"] != false {
		t.Fatalf("list = %v", out)
	}
	keys := obj{"keys": []any{kiosk["key"], person["key"], "-unknown merchant"}}
	e.want(http.StatusServiceUnavailable, "POST", base+"/suggest-categories", keys, e.owner)

	var mu sync.Mutex
	var sent []string
	aiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		sent = append(sent, string(raw))
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(obj{"choices": []any{obj{"message": obj{"content": `{"category_name":"Shopping","confidence":70}`}}}})
	}))
	defer aiSrv.Close()
	e.want(200, "PUT", "/admin/ai", obj{"provider": "openai_compatible", "base_url": aiSrv.URL + "/v1", "model": "m", "pii_mode": "strict", "category_prompt": ""}, e.owner)

	if ms, _ = list(); ms[1].(map[string]any)["ai_withheld"] != true {
		t.Error("a possible person must be marked")
	}
	got := e.want(200, "POST", base+"/suggest-categories", keys, e.owner)["suggestions"].([]any)
	if len(got) != 1 || got[0].(map[string]any)["key"] != kiosk["key"] || got[0].(map[string]any)["category_name"] != "Shopping" {
		t.Fatalf("suggestions = %v", got)
	}
	if len(sent) != 1 || strings.Contains(sent[0], "Erika") || strings.Contains(sent[0], "400") {
		t.Fatalf("sent to the AI: %v", sent)
	}
	if category(latest) != "" {
		t.Error("a suggestion was stored without confirmation")
	}
	e.want(400, "POST", base+"/suggest-categories", obj{"keys": []any{}}, e.owner)

	id := got[0].(map[string]any)["category_id"]
	e.want(200, "PATCH", "/workspaces/"+e.ws+"/transactions/"+latest, obj{"category_id": id}, e.owner)
	if category(first) != "Shopping" || category(latest) != "Shopping" {
		t.Errorf("after confirming: %q and %q", category(first), category(latest))
	}
	if ms, _ = list(); len(ms) != 1 {
		t.Errorf("still open: %v", ms)
	}
}
