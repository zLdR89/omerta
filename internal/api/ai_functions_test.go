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
)

// aiEnv is a workspace with bookings and an AI server that records what it gets.
type aiEnv struct {
	*membersEnv
	srv   *Server
	mu    sync.Mutex
	sent  []string
	reply string
}

func newAIEnv(t *testing.T) *aiEnv {
	t.Helper()
	ctx := context.Background()
	base, srv := newMembersEnvServer(t)
	e := &aiEnv{membersEnv: base, srv: srv, reply: `{"category_name":"Shopping","confidence":70}`}
	conn := &domain.Connection{WorkspaceID: e.ws, Provider: "manual_import", Name: "Test", Status: "active"}
	if err := e.st.CreateConnection(ctx, conn); err != nil {
		t.Fatal(err)
	}
	acct := &domain.Account{WorkspaceID: e.ws, ConnectionID: conn.ID, Name: "Giro", Currency: "EUR", BalanceMinor: 777}
	if err := e.st.UpsertAccount(ctx, acct); err != nil {
		t.Fatal(err)
	}
	for i, b := range []struct {
		name   string
		amount int64
	}{{"Sample Kiosk", -300}, {"Sample Kiosk", -400}, {"Other Kiosk", -50}, {"Erika Mustermann", -5000}, {"Erika", -100}} {
		tx := &domain.Transaction{WorkspaceID: e.ws, AccountID: acct.ID, DedupHash: fmt.Sprint("h", i), AmountMinor: b.amount, Currency: "EUR",
			BookingDate: time.Date(2025, 1, i+1, 0, 0, 0, 0, time.UTC), CounterpartyName: b.name, Status: "booked"}
		if _, err := e.st.UpsertTransaction(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
	aiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		e.mu.Lock()
		defer e.mu.Unlock()
		e.sent = append(e.sent, string(raw))
		_ = json.NewEncoder(w).Encode(obj{"choices": []any{obj{"message": obj{"content": e.reply}}}})
	}))
	t.Cleanup(aiSrv.Close)
	e.want(200, "PUT", "/admin/ai", obj{"provider": "openai_compatible", "base_url": aiSrv.URL + "/v1", "model": "m", "pii_mode": "strict", "category_prompt": ""}, e.owner)
	return e
}

func (e *aiEnv) requests() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.sent...)
}

func TestAsk(t *testing.T) {
	e := newAIEnv(t)
	e.reply = `{"kind":"spending","period":"all","category":"","merchant":"PERSON_1","group_by":""}`
	path := "/workspaces/" + e.ws + "/ask"
	ask := obj{"question": "Wie viel ging 2025 an Erika Mustermann?", "preview": true}

	sent := e.want(200, "POST", path, ask, e.owner)["sent"].(map[string]any)
	if len(e.requests()) != 0 {
		t.Fatal("the preview was sent")
	}
	if sent["question"] != "Wie viel ging 2025 an PERSON_1?" || strings.Contains(sent["message"].(string), "Erika") {
		t.Fatalf("preview = %v", sent)
	}
	ask["preview"] = false
	out := e.want(200, "POST", path, ask, e.owner)
	got := e.requests()
	if len(got) != 1 {
		t.Fatalf("requests: %v", got)
	}
	for _, private := range []string{"Erika", "Mustermann", "5000", "777", "Giro", "Kiosk"} {
		if strings.Contains(got[0], private) {
			t.Errorf("%q was sent to the AI", private)
		}
	}
	a := out["answer"].(map[string]any)
	total := a["totals"].([]any)[0].(map[string]any)
	if out["understood"] != true || total["amount_minor"] != float64(5000) || a["booking_count"] != float64(1) || a["query"].(map[string]any)["merchant"] != "Erika Mustermann" {
		t.Fatalf("answer = %v", out)
	}

	e.reply = `{"kind":"none"}`
	if out = e.want(200, "POST", path, obj{"question": "Soll ich Aktien kaufen?"}, e.owner); out["understood"] != false || out["answer"] != nil {
		t.Errorf("not understood: %v", out)
	}
	e.want(400, "POST", path, obj{"question": "  "}, e.owner)
	e.want(400, "POST", path, obj{"question": strings.Repeat("ü", 301)}, e.owner)
	n := len(e.requests())
	e.want(200, "PUT", "/workspaces/"+e.ws, obj{"ai_questions": "off"}, e.owner)
	e.want(http.StatusConflict, "POST", path, ask, e.owner)
	if len(e.requests()) != n {
		t.Error("a switched off function asked the AI")
	}
	e.want(200, "PUT", "/workspaces/"+e.ws, obj{"ai_questions": "click"}, e.owner)
	e.srv.askLimiter = newAuthRateLimiter(1, time.Minute)
	e.want(200, "POST", path, ask, e.owner)
	e.want(http.StatusTooManyRequests, "POST", path, ask, e.owner)
}

func TestAICategoriesSwitchAndAutomaticRun(t *testing.T) {
	e := newAIEnv(t)
	base := "/workspaces/" + e.ws
	merchants := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, m := range e.want(200, "GET", base+"/merchants/uncategorized", nil, e.owner)["merchants"].([]any) {
			out[m.(map[string]any)["name"].(string)] = m.(map[string]any)
		}
		return out
	}
	wait := func() {
		t.Helper()
		for range 500 {
			if _, running := e.srv.aiRuns.Load(e.ws); !running {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("the automatic run does not end")
	}
	for _, bad := range []obj{{"ai_categories": "always"}, {"ai_questions": "auto"}} {
		e.want(400, "PUT", base, bad, e.owner)
	}

	e.srv.SuggestAfterSync(e.ws) // default: only on click
	e.want(200, "PUT", base, obj{"ai_categories": "off"}, e.owner)
	e.srv.SuggestAfterSync(e.ws)
	key := merchants()["Sample Kiosk"]["key"]
	e.want(http.StatusConflict, "POST", base+"/merchants/suggest-categories", obj{"keys": []any{key}}, e.owner)
	e.want(http.StatusConflict, "POST", base+"/transactions/suggest-categories", obj{}, e.owner)
	wait()
	if len(e.requests()) != 0 {
		t.Fatalf("asked without being told to: %v", e.requests())
	}

	e.want(200, "PUT", base, obj{"ai_categories": "auto"}, e.owner)
	e.srv.SuggestAfterSync(e.ws)
	wait()
	if got := e.requests(); len(got) != 2 || strings.Contains(strings.Join(got, ""), "Erika") {
		t.Fatalf("requests of the automatic run: %v", got)
	}
	ms := merchants()
	if ms["Sample Kiosk"]["suggested_category_id"] == nil || ms["Erika"]["ai_withheld"] != true || ms["Erika Mustermann"]["ai_withheld"] != true {
		t.Fatalf("list = %v", ms)
	}
	txs, err := e.st.ListTransactions(context.Background(), domain.TransactionFilter{WorkspaceID: e.ws, Unlimited: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, tx := range txs {
		if tx.CategoryID != nil {
			t.Error("the automatic run changed a booking")
		}
	}
	e.srv.SuggestAfterSync(e.ws)
	wait()
	if len(e.requests()) != 2 {
		t.Error("a merchant was asked about twice")
	}
}
