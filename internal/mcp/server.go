package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/intel"
	"github.com/zLdR89/omerta/internal/privacy"
	"github.com/zLdR89/omerta/internal/store"
)

const ProtocolVersion = "2025-03-26"

// Server implements a strictly read-only Model Context Protocol (MCP) server over
// JSON-RPC 2.0 (HTTP POST /mcp and stdio), enforcing scoped tokens and PII redaction.
type Server struct {
	store   *store.Store
	authSvc *auth.Service
	version string
}

// NewServer constructs a read-only MCP server.
func NewServer(st *store.Store, authSvc *auth.Service, version string) *Server {
	if version == "" {
		version = "dev"
	}
	return &Server{store: st, authSvc: authSvc, version: version}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id,omitempty"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type callToolParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type toolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type callToolResult struct {
	Content []toolContent `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

// ServeHTTP handles MCP JSON-RPC 2.0 requests over HTTP with Bearer token / session auth.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	principal, err := s.authSvc.AuthenticateRequest(r.Context(), r)
	if err == nil && principal.Kind == "device" {
		// Paired mobile device tokens are app credentials, not MCP credentials (ADR-0009).
		err = auth.ErrForbidden
	}
	if err != nil {
		writeHTTPJSON(w, http.StatusUnauthorized, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32001, Message: "authentication required"},
		})
		return
	}

	// Enforce that MCP tokens are strictly scoped to a workspace (or explicitly supplied via header for session callers).
	workspaceID := principal.WorkspaceID
	if workspaceID == "" {
		workspaceID = strings.TrimSpace(r.Header.Get("X-Omerta-Workspace-ID"))
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		writeHTTPJSON(w, http.StatusBadRequest, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "failed to read request body"},
		})
		return
	}

	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeHTTPJSON(w, http.StatusBadRequest, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "invalid JSON-RPC payload"},
		})
		return
	}

	resp := s.HandleRequest(r.Context(), principal, workspaceID, req)
	if resp == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeHTTPJSON(w, http.StatusOK, resp)
}

// ServeStdio serves line-delimited JSON-RPC 2.0 MCP messages over r/w using a scoped bearer token.
func (s *Server) ServeStdio(ctx context.Context, r io.Reader, w io.Writer, rawBearerToken string) error {
	principal, err := s.authSvc.AuthenticateBearerToken(ctx, rawBearerToken)
	if err == nil && principal.Kind == "device" {
		err = auth.ErrForbidden
	}
	if err != nil {
		return fmt.Errorf("authenticate MCP stdio token: %w", err)
	}

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(w)

	for scanner.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(rpcResponse{
				JSONRPC: "2.0",
				Error:   &rpcError{Code: -32700, Message: "parse error"},
			})
			continue
		}
		if resp := s.HandleRequest(ctx, principal, principal.WorkspaceID, req); resp != nil {
			if err := enc.Encode(resp); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}

// HandleRequest dispatches a single MCP JSON-RPC request under the authenticated Principal.
func (s *Server) HandleRequest(ctx context.Context, p *auth.Principal, defaultWorkspaceID string, req rpcRequest) *rpcResponse {
	switch req.Method {
	case "initialize":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": ProtocolVersion,
				"serverInfo": map[string]string{
					"name":    "omerta-mcp",
					"version": s.version,
				},
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
			},
		}

	case "notifications/initialized":
		return nil

	case "ping":
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}

	case "tools/list":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": s.toolDefinitions(),
			},
		}

	case "tools/call":
		var params callToolParams
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "invalid tools/call params"},
			}
		}
		result, rpcErr := s.callTool(ctx, p, defaultWorkspaceID, params)
		if rpcErr != nil {
			return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: rpcErr}
		}
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result}

	default:
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: fmt.Sprintf("method %q not found", req.Method)},
		}
	}
}

func (s *Server) toolDefinitions() []toolDefinition {
	wsProp := map[string]any{
		"type":        "string",
		"description": "Optional target workspace UUID (for multi-workspace tokens; defaults to primary workspace)",
	}
	return []toolDefinition{
		{
			Name:        "list_workspaces",
			Description: "List all workspaces accessible to the current token (Personal, Business, Household) so multi-workspace callers can pick a workspace_id.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "list_accounts",
			Description: "List read-only financial accounts and balances (int64 minor units) in the authorized workspace, filtered by PII redaction mode.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"workspace_id": wsProp,
				},
			},
		},
		{
			Name:        "query_transactions",
			Description: "Query normalized transactions with optional filters (workspace, date range, account, category, search term). All monetary values are int64 minor units and PII-redacted.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"workspace_id":               wsProp,
					"account_id":                 map[string]any{"type": "string"},
					"category_id":                map[string]any{"type": "string"},
					"from_date":                  map[string]any{"type": "string", "description": "YYYY-MM-DD"},
					"to_date":                    map[string]any{"type": "string", "description": "YYYY-MM-DD"},
					"search":                     map[string]any{"type": "string"},
					"exclude_internal_transfers": map[string]any{"type": "boolean"},
					"limit":                      map[string]any{"type": "integer", "minimum": 1, "maximum": 500},
				},
			},
		},
		{
			Name:        "spending_summary",
			Description: "Aggregate inflows, outflows, net cashflow, and category totals (int64 minor units, excluding internal transfers).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"workspace_id": wsProp,
					"from_date":    map[string]any{"type": "string", "description": "YYYY-MM-DD"},
					"to_date":      map[string]any{"type": "string", "description": "YYYY-MM-DD"},
				},
			},
		},
		{
			Name:        "list_contracts",
			Description: "List detected and tracked recurring contracts/subscriptions in the authorized workspace.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"workspace_id": wsProp,
					"status":       map[string]any{"type": "string", "enum": []string{"active", "paused", "cancelled", "all"}},
				},
			},
		},
		{
			Name:        "detect_price_increases",
			Description: "Detect recurring subscription or utility price increases with exact minor-unit deltas and basis-point increase ratios.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"workspace_id": wsProp,
				},
			},
		},
		{
			Name:        "cashflow_forecast",
			Description: "Forecast liquidity, upcoming fixed contract obligations, and free-to-spend balance (int64 minor units) over a horizon in days.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"workspace_id": wsProp,
					"horizon_days": map[string]any{"type": "integer", "minimum": 1, "maximum": 365, "default": 30},
				},
			},
		},
		{
			Name:        "budget_status",
			Description: "Evaluate configured monthly/yearly category budgets against actual spending in exact int64 minor units.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"workspace_id": wsProp,
				},
			},
		},
		{
			Name:        "portfolio_summary",
			Description: "Summarize investment/depot holdings and total net worth (cash + portfolio) in exact int64 minor units and micro-shares.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"workspace_id": wsProp,
				},
			},
		},
	}
}

func (s *Server) callTool(ctx context.Context, p *auth.Principal, workspaceID string, params callToolParams) (*callToolResult, *rpcError) {
	piiMode, err := privacy.ParseMode(p.PIIMode)
	if err != nil {
		piiMode = privacy.ModeStrict
	}
	if piiMode == privacy.ModeDisabled {
		piiMode = privacy.ModeStrict
	}

	// Allow optional workspace_id override inside tool arguments (authorization checked per tool).
	if len(params.Arguments) > 0 {
		var wsArg struct {
			WorkspaceID string `json:"workspace_id"`
		}
		if json.Unmarshal(params.Arguments, &wsArg) == nil && strings.TrimSpace(wsArg.WorkspaceID) != "" {
			workspaceID = strings.TrimSpace(wsArg.WorkspaceID)
		}
	}

	if params.Name == "list_workspaces" {
		wsList, err := s.authSvc.ListAccessibleWorkspaces(ctx, p)
		if err != nil {
			return errorToolResult(err), nil
		}
		if wsList == nil {
			wsList = []domain.Workspace{}
		}
		encoded, err := json.Marshal(map[string]any{
			"pii_mode":   piiMode,
			"workspaces": wsList,
		})
		if err != nil {
			return errorToolResult(err), nil
		}
		return &callToolResult{Content: []toolContent{{Type: "text", Text: string(encoded)}}}, nil
	}

	if workspaceID == "" {
		return nil, &rpcError{Code: -32602, Message: "workspace scope is required"}
	}

	var payload any
	switch params.Name {
	case "list_accounts":
		if err := s.requireReadScope(ctx, p, workspaceID, auth.ScopeReadAccounts); err != nil {
			return nil, &rpcError{Code: -32003, Message: err.Error()}
		}
		accts, err := s.store.ListAccounts(ctx, workspaceID)
		if err != nil {
			return errorToolResult(err), nil
		}
		redacted := make([]privacy.RedactedAccount, 0, len(accts))
		for _, a := range accts {
			redacted = append(redacted, privacy.RedactAccount(piiMode, a))
		}
		payload = map[string]any{"pii_mode": piiMode, "accounts": redacted}

	case "query_transactions":
		if err := s.requireReadScope(ctx, p, workspaceID, auth.ScopeReadTransactions); err != nil {
			return nil, &rpcError{Code: -32003, Message: err.Error()}
		}
		var args struct {
			AccountID               string `json:"account_id"`
			CategoryID              string `json:"category_id"`
			FromDate                string `json:"from_date"`
			ToDate                  string `json:"to_date"`
			Search                  string `json:"search"`
			ExcludeInternalTransfer bool   `json:"exclude_internal_transfers"`
			Limit                   int    `json:"limit"`
		}
		if len(params.Arguments) > 0 {
			_ = json.Unmarshal(params.Arguments, &args)
		}
		filter := domain.TransactionFilter{
			WorkspaceID:             workspaceID,
			AccountID:               args.AccountID,
			CategoryID:              args.CategoryID,
			Search:                  args.Search,
			ExcludeInternalTransfer: args.ExcludeInternalTransfer,
			Limit:                   args.Limit,
		}
		if args.FromDate != "" {
			if t, err := time.Parse("2006-01-02", args.FromDate); err == nil {
				filter.FromDate = &t
			}
		}
		if args.ToDate != "" {
			if t, err := time.Parse("2006-01-02", args.ToDate); err == nil {
				end := t.Add(24*time.Hour - time.Nanosecond)
				filter.ToDate = &end
			}
		}

		txs, err := s.store.ListTransactions(ctx, filter)
		if err != nil {
			return errorToolResult(err), nil
		}
		cats, _ := s.store.ListCategories(ctx, workspaceID)
		catMap := make(map[string]string, len(cats))
		for _, c := range cats {
			catMap[c.ID] = c.Name
		}

		redacted := make([]privacy.RedactedTransaction, 0, len(txs))
		for _, tx := range txs {
			catName := ""
			if tx.CategoryID != nil {
				catName = catMap[*tx.CategoryID]
			}
			redacted = append(redacted, privacy.RedactTransaction(piiMode, tx, catName))
		}
		payload = map[string]any{"pii_mode": piiMode, "count": len(redacted), "transactions": redacted}

	case "spending_summary":
		if err := s.requireReadScope(ctx, p, workspaceID, auth.ScopeReadAnalytics); err != nil {
			return nil, &rpcError{Code: -32003, Message: err.Error()}
		}
		var args struct {
			FromDate string `json:"from_date"`
			ToDate   string `json:"to_date"`
		}
		if len(params.Arguments) > 0 {
			_ = json.Unmarshal(params.Arguments, &args)
		}
		filter := domain.TransactionFilter{
			WorkspaceID:             workspaceID,
			ExcludeInternalTransfer: true,
			Limit:                   1000,
		}
		if args.FromDate != "" {
			if t, err := time.Parse("2006-01-02", args.FromDate); err == nil {
				filter.FromDate = &t
			}
		}
		if args.ToDate != "" {
			if t, err := time.Parse("2006-01-02", args.ToDate); err == nil {
				end := t.Add(24*time.Hour - time.Nanosecond)
				filter.ToDate = &end
			}
		}
		txs, err := s.store.ListTransactions(ctx, filter)
		if err != nil {
			return errorToolResult(err), nil
		}
		cats, _ := s.store.ListCategories(ctx, workspaceID)
		payload = map[string]any{
			"pii_mode":  piiMode,
			"summaries": intel.ComputeSpendingSummary(txs, cats),
		}

	case "list_contracts":
		if err := s.requireAnyReadScope(ctx, p, workspaceID, auth.ScopeReadContracts, auth.ScopeReadAnalytics); err != nil {
			return nil, &rpcError{Code: -32003, Message: err.Error()}
		}
		var args struct {
			Status string `json:"status"`
		}
		if len(params.Arguments) > 0 {
			_ = json.Unmarshal(params.Arguments, &args)
		}
		contracts, err := s.store.ListContracts(ctx, workspaceID)
		if err != nil {
			return errorToolResult(err), nil
		}
		filtered := make([]domain.Contract, 0, len(contracts))
		for _, c := range contracts {
			if args.Status != "" && args.Status != "all" && c.Status != args.Status {
				continue
			}
			c.Name = privacy.SanitizeText(piiMode, c.Name)
			c.ProviderName = privacy.SanitizeText(piiMode, c.ProviderName)
			filtered = append(filtered, c)
		}
		payload = map[string]any{"pii_mode": piiMode, "contracts": filtered}

	case "detect_price_increases":
		if err := s.requireAnyReadScope(ctx, p, workspaceID, auth.ScopeReadAnalytics, auth.ScopeReadContracts); err != nil {
			return nil, &rpcError{Code: -32003, Message: err.Error()}
		}
		contracts, err := s.store.ListContracts(ctx, workspaceID)
		if err != nil {
			return errorToolResult(err), nil
		}
		txs, err := s.store.ListTransactions(ctx, domain.TransactionFilter{
			WorkspaceID:             workspaceID,
			ExcludeInternalTransfer: true,
			Limit:                   1000,
		})
		if err != nil {
			return errorToolResult(err), nil
		}
		alerts := intel.DetectPriceIncreasesFromContracts(workspaceID, contracts, txs)
		for i := range alerts {
			alerts[i].ProviderName = privacy.SanitizeText(piiMode, alerts[i].ProviderName)
		}
		payload = map[string]any{"pii_mode": piiMode, "alerts": alerts}

	case "cashflow_forecast":
		if err := s.requireReadScope(ctx, p, workspaceID, auth.ScopeReadAnalytics); err != nil {
			return nil, &rpcError{Code: -32003, Message: err.Error()}
		}
		var args struct {
			HorizonDays int `json:"horizon_days"`
		}
		if len(params.Arguments) > 0 {
			_ = json.Unmarshal(params.Arguments, &args)
		}
		accts, err := s.store.ListAccounts(ctx, workspaceID)
		if err != nil {
			return errorToolResult(err), nil
		}
		contracts, err := s.store.ListContracts(ctx, workspaceID)
		if err != nil {
			return errorToolResult(err), nil
		}
		forecasts := intel.ComputeCashflowForecast(accts, contracts, time.Now().UTC(), args.HorizonDays)
		for i := range forecasts {
			for j := range forecasts[i].UpcomingObligations {
				forecasts[i].UpcomingObligations[j].ProviderName = privacy.SanitizeText(piiMode, forecasts[i].UpcomingObligations[j].ProviderName)
			}
			for j := range forecasts[i].UpcomingIncome {
				forecasts[i].UpcomingIncome[j].ProviderName = privacy.SanitizeText(piiMode, forecasts[i].UpcomingIncome[j].ProviderName)
			}
		}
		payload = map[string]any{"pii_mode": piiMode, "forecasts": forecasts}

	case "budget_status":
		if err := s.requireReadScope(ctx, p, workspaceID, auth.ScopeReadAnalytics); err != nil {
			return nil, &rpcError{Code: -32003, Message: err.Error()}
		}
		budgets, err := s.store.ListBudgets(ctx, workspaceID, "")
		if err != nil {
			return errorToolResult(err), nil
		}
		cats, _ := s.store.ListCategories(ctx, workspaceID)
		accts, _ := s.store.ListAccounts(ctx, workspaceID)
		txs, err := s.store.ListTransactions(ctx, domain.TransactionFilter{
			WorkspaceID:             workspaceID,
			ExcludeInternalTransfer: true,
			Unlimited:               true,
		})
		if err != nil {
			return errorToolResult(err), nil
		}
		statuses := intel.ComputeBudgetStatuses(budgets, cats, accts, txs, time.Now().UTC())
		payload = map[string]any{"pii_mode": piiMode, "budgets": statuses}

	case "portfolio_summary":
		if err := s.requireAnyReadScope(ctx, p, workspaceID, auth.ScopeReadAnalytics, auth.ScopeReadAccounts); err != nil {
			return nil, &rpcError{Code: -32003, Message: err.Error()}
		}
		accts, err := s.store.ListAccounts(ctx, workspaceID)
		if err != nil {
			return errorToolResult(err), nil
		}
		holdings, err := s.store.ListHoldingDetails(ctx, workspaceID, "")
		if err != nil {
			return errorToolResult(err), nil
		}
		if holdings == nil {
			holdings = []domain.HoldingDetail{}
		}
		payload = map[string]any{
			"pii_mode":  piiMode,
			"net_worth": intel.ComputeNetWorth(accts, holdings),
			"holdings":  holdings,
		}

	default:
		return nil, &rpcError{Code: -32601, Message: fmt.Sprintf("unknown read-only MCP tool %q", params.Name)}
	}

	encoded, err := json.Marshal(payload)
	if err != nil {
		return errorToolResult(err), nil
	}
	return &callToolResult{
		Content: []toolContent{{Type: "text", Text: string(encoded)}},
	}, nil
}

func (s *Server) requireReadScope(ctx context.Context, p *auth.Principal, workspaceID, scope string) error {
	if !auth.IsReadScope(scope) {
		return errors.New("MCP server only permits read-only scopes")
	}
	if err := s.authSvc.AuthorizeWorkspace(ctx, p, workspaceID, scope); err != nil {
		return fmt.Errorf("insufficient scope: requires %s", scope)
	}
	return nil
}

func (s *Server) requireAnyReadScope(ctx context.Context, p *auth.Principal, workspaceID string, scopes ...string) error {
	for _, sc := range scopes {
		if auth.IsReadScope(sc) && s.authSvc.AuthorizeWorkspace(ctx, p, workspaceID, sc) == nil {
			return nil
		}
	}
	return fmt.Errorf("insufficient scope: requires one of %s", strings.Join(scopes, ", "))
}

func errorToolResult(err error) *callToolResult {
	return &callToolResult{
		Content: []toolContent{{Type: "text", Text: err.Error()}},
		IsError: true,
	}
}

func writeHTTPJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
