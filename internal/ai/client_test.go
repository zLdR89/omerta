package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/privacy"
)

func TestAIClientDisabledMakesZeroRequests(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client, err := NewClient(Config{
		BaseURL: srv.URL,
		Model:   "llama3.1:8b",
		PIIMode: privacy.ModeDisabled,
	}, srv.Client())
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	_, err = client.SuggestCategory(context.Background(), domain.Transaction{CounterpartyName: "Test"}, nil, nil)
	if !errors.Is(err, privacy.ErrAIDisabled) {
		t.Fatalf("expected ErrAIDisabled, got %v", err)
	}
	if called {
		t.Fatal("disabled AI mode must NEVER send outbound HTTP requests")
	}
}

func TestAIClientStrictPIIRedactionBeforeOutbound(t *testing.T) {
	var capturedBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		capturedBody = string(raw)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]string{
					"role":    "assistant",
					"content": `{"category_name":"Housing","confidence":91,"reason":"Recurring rent payment"}`,
				},
			}},
		})
	}))
	defer srv.Close()

	client, err := NewClient(Config{
		BaseURL: srv.URL,
		Model:   "gpt-4o-mini",
		APIKey:  "test-key",
		PIIMode: privacy.ModeStrict,
	}, srv.Client())
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	tx := domain.Transaction{
		ID:               "tx-1",
		BookingDate:      time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		AmountMinor:      -95000,
		Currency:         "EUR",
		CounterpartyName: "Erika Mustermann",
		RemittanceInfo:   "Rent DE89370400440532013000 Hauptstraße 42, 10115 Berlin",
		Status:           "booked",
	}
	cats := []domain.Category{{Name: "Housing"}, {Name: "Groceries"}}

	sugg, err := client.SuggestCategory(context.Background(), tx, cats, nil)
	if err != nil {
		t.Fatalf("SuggestCategory: %v", err)
	}
	if sugg.CategoryName != "Housing" || sugg.Confidence != 91 {
		t.Fatalf("unexpected suggestion: %+v", sugg)
	}

	// Assert zero raw PII reached the outbound LLM HTTP server!
	for _, secret := range []string{"Erika", "Mustermann", "DE89370400440532013000", "Hauptstraße"} {
		if strings.Contains(capturedBody, secret) {
			t.Fatalf("outbound LLM payload leaked PII %q: %s", secret, capturedBody)
		}
	}
}

func TestMerchantRequestSendsOnlyNameAndDirection(t *testing.T) {
	var bodies []map[string]any
	answer := `{"category_name":"groceries","confidence":80}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		bodies = append(bodies, b)
		if _, tuned := b["reasoning_effort"]; tuned {
			http.Error(w, "unknown parameter", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": answer}}}})
	}))
	defer srv.Close()
	client := func(mode privacy.Mode) *Client {
		c, err := NewClient(Config{BaseURL: srv.URL, Model: "m", PIIMode: mode}, srv.Client())
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	cats := []domain.Category{{Name: "Groceries"}, {Name: "My own"}}
	ctx := context.Background()

	c := client(privacy.ModeStrict)
	got, err := c.SuggestMerchantCategory(ctx, "Sample Markt", false, cats, nil)
	if err != nil || got.CategoryName != "Groceries" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if len(bodies) != 2 {
		t.Fatalf("%d requests, want the tuned one and the plain one", len(bodies))
	}
	user := bodies[1]["messages"].([]any)[1].(map[string]any)["content"].(string)
	if user != `{"merchant":"Sample Markt","direction":"money spent"}` {
		t.Fatalf("sent %s", user)
	}
	answer = `{"category_name":"Made up","confidence":99}`
	if got, err = c.SuggestMerchantCategory(ctx, "Sample Markt", true, cats, nil); err != nil || got.CategoryName != "" {
		t.Fatalf("an invented category must not be used: %+v, %v", got, err)
	}
	if len(bodies) != 3 {
		t.Fatal("a server without the parameters must be asked plainly from then on")
	}
	if _, err := c.SuggestMerchantCategory(ctx, "Erika Mustermann", false, cats, nil); !errors.Is(err, ErrPossiblePerson) || len(bodies) != 3 {
		t.Fatalf("strict mode sent a person's name (%v)", err)
	}
	if _, err := client(privacy.ModeDisabled).SuggestMerchantCategory(ctx, "Sample Markt", false, cats, nil); !errors.Is(err, privacy.ErrAIDisabled) || len(bodies) != 3 {
		t.Fatalf("disabled AI sent something (%v)", err)
	}
}

func TestBookingRequestLeavesOutAmountDateAndAccount(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{}"}}]}`))
	}))
	defer srv.Close()
	c, err := NewClient(Config{BaseURL: srv.URL, Model: "m", PIIMode: privacy.ModeBalanced}, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	tx := domain.Transaction{ID: "tx-secret", AccountID: "acc-secret", AmountMinor: -987654, Currency: "EUR", CounterpartyName: "Sample Markt",
		RemittanceInfo: "Invoice", BookingDate: time.Date(2031, 5, 6, 0, 0, 0, 0, time.UTC)}
	if _, err := c.SuggestCategory(context.Background(), tx, nil, nil); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"tx-secret", "acc-secret", "987654", "9876", "2031"} {
		if strings.Contains(body, s) {
			t.Errorf("request contains %q", s)
		}
	}
}
