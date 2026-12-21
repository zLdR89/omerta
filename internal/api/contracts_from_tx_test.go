package api

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/demo"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/mcp"
	"github.com/zLdR89/omerta/internal/store"
)

func TestContractFromTransactionsAndDetectRefresh(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "c.db")
	st, err := store.Open(ctx, "sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	vault, _ := crypto.NewVault(demo.DemoMasterKey())
	summary, err := demo.Seed(ctx, st, vault, demo.SeedOptions{DBDSN: dbPath})
	if err != nil {
		t.Fatal(err)
	}
	authSvc := auth.NewService(st, false, time.Hour)
	srv := NewServer(st, vault, authSvc, connector.NewSyncService(st, vault, connector.NewRegistry(), nil), nil, mcp.NewServer(st, authSvc, "test"), nil)
	h := srv.Handler()
	_, cookie, err := authSvc.Login(ctx, demo.DemoEmail, demo.DemoPassword)
	if err != nil {
		t.Fatal(err)
	}
	ws := summary.PersonalWorkspaceID
	base := "/api/v1/workspaces/" + ws

	txs, err := st.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: ws, Unlimited: true})
	if err != nil {
		t.Fatal(err)
	}
	var costs []string
	var income string
	for _, tx := range txs {
		if tx.CounterpartyName == "Apotheke am Park" && tx.AmountMinor < 0 && len(costs) < 2 {
			costs = append(costs, tx.ID)
		}
		if tx.AmountMinor > 0 && income == "" && !tx.IsInternalTransfer {
			income = tx.ID
		}
	}
	if len(costs) < 2 || income == "" {
		t.Fatalf("demo data lacks the needed bookings: %d costs, income %q", len(costs), income)
	}

	rec := doJSONReq(t, h, http.MethodPost, base+"/contracts/from-transactions", map[string]any{"transaction_ids": costs, "name": "Apotheke"}, cookie, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Contract domain.Contract `json:"contract"`
		Linked   int             `json:"transactions_linked"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Linked != 2 || out.Contract.Name != "Apotheke" || out.Contract.Kind != domain.ContractKindExpense || out.Contract.DetectionSource != "manual" {
		t.Fatalf("created: %+v", out)
	}
	for _, id := range costs {
		tx, _ := st.GetTransaction(ctx, ws, id)
		if tx.ContractID == nil || *tx.ContractID != out.Contract.ID {
			t.Fatalf("booking %s not linked", id)
		}
	}
	if bad := doJSONReq(t, h, http.MethodPost, base+"/contracts/from-transactions", map[string]any{"transaction_ids": []string{costs[0], income}}, cookie, ""); bad.Code != http.StatusBadRequest {
		t.Fatalf("mixed: want 400, got %d", bad.Code)
	}
	if bad := doJSONReq(t, h, http.MethodPost, base+"/contracts/from-transactions", map[string]any{"transaction_ids": []string{"00000000-0000-0000-0000-000000000000"}}, cookie, ""); bad.Code != http.StatusBadRequest {
		t.Fatalf("unknown: want 400, got %d", bad.Code)
	}

	// PUT without kind keeps the stored kind.
	c := out.Contract
	c.Kind = domain.ContractKindIncome
	if err := st.UpdateContract(ctx, &c); err != nil {
		t.Fatal(err)
	}
	put := map[string]any{"name": c.Name, "provider_name": c.ProviderName, "amount_minor": c.AmountMinor, "currency": c.Currency, "interval": c.Interval, "interval_days": c.IntervalDays, "status": "active"}
	if rec := doJSONReq(t, h, http.MethodPut, base+"/contracts/"+c.ID, put, cookie, ""); rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body.String())
	}
	if got, _ := st.GetContract(ctx, ws, c.ID); got.Kind != domain.ContractKindIncome {
		t.Fatalf("kind lost on PUT: %+v", got)
	}

	// Detection refreshes a stale heuristic contract instead of leaving it behind.
	list, _ := st.ListContracts(ctx, ws)
	var stale *domain.Contract
	for i := range list {
		if list[i].DetectionSource == "heuristic" && list[i].Interval == "monthly" {
			stale = &list[i]
			break
		}
	}
	if stale == nil {
		t.Skip("demo has no heuristic monthly contract")
	}
	old := time.Now().UTC().AddDate(-2, 0, 0)
	stale.NextDueDate = &old
	if err := st.UpdateContract(ctx, stale); err != nil {
		t.Fatal(err)
	}
	if rec := doJSONReq(t, h, http.MethodPost, base+"/contracts/detect", nil, cookie, ""); rec.Code != http.StatusOK {
		t.Fatalf("detect: %d %s", rec.Code, rec.Body.String())
	}
	got, _ := st.GetContract(ctx, ws, stale.ID)
	if got.NextDueDate == nil || !got.NextDueDate.After(old) {
		t.Fatalf("detect did not move the next due date: %+v", got.NextDueDate)
	}
}
