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

	_, err = client.SuggestCategory(context.Background(), domain.Transaction{CounterpartyName: "Test"}, nil)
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

	sugg, err := client.SuggestCategory(context.Background(), tx, cats)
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
