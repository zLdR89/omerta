package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/privacy"
)

// The preview is exactly what is sent, names are hidden on the way out and back in the query.
func TestQuestionHidesPeople(t *testing.T) {
	var body struct{ Messages []chatMessage }
	reply := `{"kind":"spending","period":"last_year","category":"","merchant":"PERSON_1","group_by":""}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": chatMessage{Content: reply}}}})
	}))
	defer srv.Close()
	c, err := NewClient(Config{BaseURL: srv.URL, Model: "m"}, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	people := privacy.NewNames([]string{"Erika Mustermann"})
	p := c.PrepareQuestion("Was ging 2025 an Erika Mustermann (DE89370400440532013000)?", []string{"Groceries", "Erikas Taschengeld"}, people, checkToday)
	q, err := c.PlanQuestion(context.Background(), p)
	if err != nil || q.Merchant != "Erika Mustermann" || q.Period != "last_year" {
		t.Fatalf("query %+v, %v", q, err)
	}
	if len(body.Messages) != 2 || body.Messages[0].Content != p.System || body.Messages[1].Content != p.Message {
		t.Errorf("sent something else than the preview: %+v", body.Messages)
	}
	for _, secret := range []string{"Erika", "Mustermann", "DE89"} {
		if strings.Contains(p.Message, secret) || strings.Contains(p.Text, secret) {
			t.Errorf("message contains %q: %s", secret, p.Message)
		}
	}
	reply = `{"kind":"spending","period":"last_year","category":"PERSON_2 Taschengeld","merchant":"","group_by":""}`
	if q, err = c.PlanQuestion(context.Background(), p); err != nil || q.Category != "Erikas Taschengeld" {
		t.Errorf("category %+v, %v", q, err)
	}
	reply = `{"kind":"spending","period":"last_year","category":"","merchant":"PERSON_9","group_by":""}`
	if q, err = c.PlanQuestion(context.Background(), p); err != nil || q.Kind != "none" {
		t.Errorf("invented person %+v, %v", q, err)
	}
}

// A first name alone as counterparty and names in the purpose stay here too.
func TestBookingRequestHidesPeople(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{}"}}]}`))
	}))
	defer srv.Close()
	c, err := NewClient(Config{BaseURL: srv.URL, Model: "m"}, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	tx := domain.Transaction{CounterpartyName: "Erika", RemittanceInfo: "Miete Max Beispiel"}
	if _, err := c.SuggestCategory(context.Background(), tx, []domain.Category{{Name: "Sparen Max"}}, checkPeople); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "Miete PERSON_1") || strings.Contains(body, "Erika") || strings.Contains(body, "Max") {
		t.Errorf("sent: %s", body)
	}
}

func TestOtherModesStayInTheOwnNetwork(t *testing.T) {
	ctx := context.Background()
	for _, mode := range []privacy.Mode{privacy.ModeBalanced, privacy.ModeFull} {
		for name, cfg := range map[string]Config{
			"built-in cloud": {Provider: ProviderOpenAI, APIKey: "k"},
			"public address": {BaseURL: "https://198.51.100.7/v1"},
		} {
			cfg.PIIMode, cfg.Model = mode, "m"
			if _, err := NewClient(cfg, nil); err == nil {
				t.Errorf("%s with %s was accepted", name, mode)
			}
			if got := cfg.OrStrict(); got.PIIMode != privacy.ModeStrict {
				t.Errorf("%s with %s falls back to %s", name, mode, got.PIIMode)
			}
		}
		confirmed := Config{BaseURL: "https://198.51.100.7/v1", Model: "m", PIIMode: mode, OutsideConfirmed: true}
		if _, err := NewClient(confirmed, nil); err != nil || confirmed.OrStrict().PIIMode != mode || confirmed.CheckNetwork(ctx) != nil {
			t.Errorf("confirmed address with %s refused: %v", mode, err)
		}
		cloud := Config{Provider: ProviderOpenAI, APIKey: "k", Model: "m", PIIMode: mode, OutsideConfirmed: true}
		if _, err := NewClient(cloud, nil); err == nil {
			t.Errorf("a confirmation must not open the built-in cloud for %s", mode)
		}
		own := Config{BaseURL: "http://127.0.0.1:1/v1", Model: "m", PIIMode: mode}
		if _, err := NewClient(own, nil); err != nil || own.OrStrict().PIIMode != mode || own.CheckNetwork(ctx) != nil {
			t.Errorf("own server with %s refused: %v", mode, err)
		}
	}
}
