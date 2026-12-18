package domain

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// User represents a local Omerta user account.
type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"` // "admin" or "user"
	CreatedAt    time.Time `json:"created_at"`
}

// Session represents an authenticated HTTP cookie session.
type Session struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	TokenHash string    `json:"-"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

// Workspace isolates financial data (e.g., Personal, Business, Household).
type Workspace struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Kind            string    `json:"kind"` // "personal", "business", "household"
	DefaultCurrency string    `json:"default_currency"`
	CreatedAt       time.Time `json:"created_at"`
}

// NormalizeWorkspaceKind validates and normalizes a workspace kind (defaults to "personal").
func NormalizeWorkspaceKind(raw string) (string, error) {
	k := strings.ToLower(strings.TrimSpace(raw))
	if k == "" {
		return "personal", nil
	}
	switch k {
	case "personal", "business", "household":
		return k, nil
	default:
		return "", fmt.Errorf("invalid workspace kind %q: must be personal, business, or household", raw)
	}
}

// Person represents an owner/member attribution label inside a workspace (e.g., Partner A, Partner B, Shared).
type Person struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Name        string    `json:"name"`
	Color       string    `json:"color,omitempty"`
	IsShared    bool      `json:"is_shared"`
	CreatedAt   time.Time `json:"created_at"`
}

// WorkspaceMember maps a user to a workspace with a role.
type WorkspaceMember struct {
	WorkspaceID string    `json:"workspace_id"`
	UserID      string    `json:"user_id"`
	Role        string    `json:"role"` // "owner", "editor", "viewer"
	CreatedAt   time.Time `json:"created_at"`
}

// Connection represents a read-only banking or import connection.
// EncryptedConfig is AES-256-GCM encrypted at rest and never exposed in JSON.
type Connection struct {
	ID               string     `json:"id"`
	WorkspaceID      string     `json:"workspace_id"`
	Provider         string     `json:"provider"` // "enable_banking", "fints", "manual_import"
	Name             string     `json:"name"`
	Status           string     `json:"status"` // "pending", "active", "expired", "error"
	ConsentExpiresAt *time.Time `json:"consent_expires_at,omitempty"`
	EncryptedConfig  string     `json:"-"`
	HasConfig        bool       `json:"has_config"`
	LastSyncAt       *time.Time `json:"last_sync_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// Account represents a bank, card, savings, cash, or brokerage cash account.
// Monetary values are strictly int64 minor units (never floats).
type Account struct {
	ID               string     `json:"id"`
	WorkspaceID      string     `json:"workspace_id"`
	ConnectionID     string     `json:"connection_id"`
	ExternalID       string     `json:"external_id"`
	Name             string     `json:"name"`
	IBANMasked       string     `json:"iban_masked,omitempty"`
	IBANHash         string     `json:"-"`
	AccountType      string     `json:"account_type"` // "checking", "savings", "card", "cash", "brokerage_cash"
	Currency         string     `json:"currency"`
	BalanceMinor     int64      `json:"balance_minor"`
	BalanceUpdatedAt *time.Time `json:"balance_updated_at,omitempty"`
	PersonID         *string    `json:"person_id,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// Transaction represents a single normalized financial transaction.
// Monetary values are strictly int64 minor units (negative = outflow, positive = inflow).
type Transaction struct {
	ID                     string     `json:"id"`
	WorkspaceID            string     `json:"workspace_id"`
	AccountID              string     `json:"account_id"`
	ExternalID             string     `json:"external_id,omitempty"`
	DedupHash              string     `json:"dedup_hash"`
	BookingDate            time.Time  `json:"booking_date"`
	ValueDate              *time.Time `json:"value_date,omitempty"`
	AmountMinor            int64      `json:"amount_minor"`
	Currency               string     `json:"currency"`
	CounterpartyName       string     `json:"counterparty_name,omitempty"`
	CounterpartyIBANMasked string     `json:"counterparty_iban_masked,omitempty"`
	RemittanceInfo         string     `json:"remittance_info,omitempty"`
	Status                 string     `json:"status"` // "booked", "pending"
	CategoryID             *string    `json:"category_id,omitempty"`
	ContractID             *string    `json:"contract_id,omitempty"`
	PersonID               *string    `json:"person_id,omitempty"`
	IsInternalTransfer     bool       `json:"is_internal_transfer"`
	RawPayloadEncrypted    string     `json:"-"`
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
}

// Category classifies transactions inside a workspace.
type Category struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	ParentID    *string   `json:"parent_id,omitempty"`
	Name        string    `json:"name"`
	Icon        string    `json:"icon,omitempty"`
	Color       string    `json:"color,omitempty"`
	IsSystem    bool      `json:"is_system"`
	CreatedAt   time.Time `json:"created_at"`
}

// RuleCondition defines deterministic matching predicates for a rule.
type RuleCondition struct {
	CounterpartyContains string `json:"counterparty_contains,omitempty"`
	CounterpartyRegex    string `json:"counterparty_regex,omitempty"`
	RemittanceContains   string `json:"remittance_contains,omitempty"`
	RemittanceRegex      string `json:"remittance_regex,omitempty"`
	AccountID            string `json:"account_id,omitempty"`
	MinAmountMinor       *int64 `json:"min_amount_minor,omitempty"`
	MaxAmountMinor       *int64 `json:"max_amount_minor,omitempty"`
	Direction            string `json:"direction,omitempty"` // "debit" (<0), "credit" (>0), "" (any)
}

// RuleAction defines mutations applied when a rule matches a transaction.
type RuleAction struct {
	AssignCategoryID       *string `json:"assign_category_id,omitempty"`
	RenameCounterparty     string  `json:"rename_counterparty,omitempty"`
	MarkInternalTransfer   *bool   `json:"mark_internal_transfer,omitempty"`
	AssignContractID       *string `json:"assign_contract_id,omitempty"`
}

// Rule is a workspace-scoped deterministic categorization/enrichment rule.
type Rule struct {
	ID              string          `json:"id"`
	WorkspaceID     string          `json:"workspace_id"`
	Name            string          `json:"name"`
	Priority        int             `json:"priority"` // lower runs first
	Enabled         bool            `json:"enabled"`
	MatchConditions json.RawMessage `json:"match_conditions"`
	Actions         json.RawMessage `json:"actions"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

// Contract represents a detected or manually tracked recurring commitment/subscription.
// ConfidenceScore is an integer 0..100 (zero floating point).
type Contract struct {
	ID                     string     `json:"id"`
	WorkspaceID            string     `json:"workspace_id"`
	Name                   string     `json:"name"`
	ProviderName           string     `json:"provider_name"`
	CategoryID             *string    `json:"category_id,omitempty"`
	PersonID               *string    `json:"person_id,omitempty"`
	AmountMinor            int64      `json:"amount_minor"`
	PreviousAmountMinor    *int64     `json:"previous_amount_minor,omitempty"`
	Currency               string     `json:"currency"`
	Interval               string     `json:"interval"` // "monthly", "quarterly", "yearly", "custom"
	IntervalDays           int        `json:"interval_days"`
	NextDueDate            *time.Time `json:"next_due_date,omitempty"`
	CancellationNoticeDays int        `json:"cancellation_notice_days"`
	RenewalDate            *time.Time `json:"renewal_date,omitempty"`
	ConfidenceScore        int        `json:"confidence_score"` // 0..100
	DetectionSource        string     `json:"detection_source"` // "heuristic", "ai", "manual"
	Status                 string     `json:"status"`           // "active", "paused", "cancelled"
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
}

// APIToken represents a scoped personal or MCP access token.
// TokenHash is SHA-256 of the raw bearer token and never returned.
// By default a token is pinned to WorkspaceID; optional WorkspaceIDs or AllWorkspaces
// enable multi-workspace read-only MCP/API access for the owning user.
type APIToken struct {
	ID            string     `json:"id"`
	UserID        string     `json:"user_id"`
	WorkspaceID   string     `json:"workspace_id"`
	WorkspaceIDs  []string   `json:"workspace_ids,omitempty"`
	AllWorkspaces bool       `json:"all_workspaces"`
	Name          string     `json:"name"`
	TokenHash     string     `json:"-"`
	TokenPrefix   string     `json:"token_prefix"`
	Scopes        []string   `json:"scopes"`
	PIIMode       string     `json:"pii_mode"` // "strict", "balanced", "full"
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	LastUsedAt    *time.Time `json:"last_used_at,omitempty"`
	RevokedAt     *time.Time `json:"revoked_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

// NotificationChannel configures a proactive alert destination (Home Assistant, ntfy, Matrix, Custom).
// EncryptedConfig holds AES-256-GCM encrypted webhook URLs/tokens and is never exposed in JSON.
type NotificationChannel struct {
	ID              string    `json:"id"`
	UserID          string    `json:"user_id"`
	WorkspaceID     *string   `json:"workspace_id,omitempty"`
	Name            string    `json:"name"`
	Preset          string    `json:"preset"` // "home_assistant", "ntfy", "matrix", "custom"
	EncryptedConfig string    `json:"-"`
	HasConfig       bool      `json:"has_config"`
	Events          []string  `json:"events"` // consent_expiring, price_increase, cancellation_deadline, budget_exceeded
	Enabled         bool      `json:"enabled"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// NotificationDelivery records a deduplicated proactive alert delivery attempt.
type NotificationDelivery struct {
	ID           string    `json:"id"`
	ChannelID    string    `json:"channel_id"`
	DedupKey     string    `json:"dedup_key"`
	EventType    string    `json:"event_type"`
	Status       string    `json:"status"` // "sent", "error"
	ErrorMessage string    `json:"error_message,omitempty"`
	SentAt       time.Time `json:"sent_at"`
}

// Budget tracks a spending limit per category (optionally per person) strictly in int64 minor units.
type Budget struct {
	ID                string    `json:"id"`
	WorkspaceID       string    `json:"workspace_id"`
	CategoryID        string    `json:"category_id"`
	PersonID          *string   `json:"person_id,omitempty"`
	Period            string    `json:"period"` // "monthly", "yearly"
	LimitMinor        int64     `json:"limit_minor"`
	Currency          string    `json:"currency"`
	AlertThresholdPct int       `json:"alert_threshold_pct"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// Security represents a tracked investment instrument (ETF, stock, bond, fund, crypto) with exact minor-unit price.
type Security struct {
	ID             string     `json:"id"`
	WorkspaceID    string     `json:"workspace_id"`
	ISIN           string     `json:"isin"`
	Ticker         string     `json:"ticker,omitempty"`
	Name           string     `json:"name"`
	AssetClass     string     `json:"asset_class"` // "etf", "stock", "bond", "fund", "crypto", "other"
	Currency       string     `json:"currency"`
	LastPriceMinor int64      `json:"last_price_minor"`
	PriceUpdatedAt *time.Time `json:"price_updated_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// Holding represents a portfolio position using scaled int64 micro-shares (1 share = 1,000,000 micros)
// and int64 minor units for all monetary figures (zero floating point).
type Holding struct {
	ID               string    `json:"id"`
	WorkspaceID      string    `json:"workspace_id"`
	AccountID        *string   `json:"account_id,omitempty"`
	PersonID         *string   `json:"person_id,omitempty"`
	SecurityID       string    `json:"security_id"`
	QuantityMicros   int64     `json:"quantity_micros"` // 1.000000 share = 1_000_000
	AvgCostMinor     int64     `json:"avg_cost_minor"`  // cost per share in minor units
	MarketValueMinor int64     `json:"market_value_minor"`
	Currency         string    `json:"currency"`
	Source           string    `json:"source"` // "manual", "csv", "trade_republic_csv"
	UpdatedAt        time.Time `json:"updated_at"`
}

// HoldingDetail enriches a Holding with its Security metadata and exact integer P&L calculations.
type HoldingDetail struct {
	Holding
	ISIN                string `json:"isin"`
	Ticker              string `json:"ticker,omitempty"`
	SecurityName        string `json:"security_name"`
	AssetClass          string `json:"asset_class"`
	LastPriceMinor      int64  `json:"last_price_minor"`
	CostBasisMinor      int64  `json:"cost_basis_minor"`
	UnrealizedGainMinor int64  `json:"unrealized_gain_minor"`
	UnrealizedGainBps   int64  `json:"unrealized_gain_bps"` // 100 bps = 1.00%
}

// SyncRun records the audit trail of a connector sync execution.
type SyncRun struct {
	ID                  string     `json:"id"`
	ConnectionID        string     `json:"connection_id"`
	StartedAt           time.Time  `json:"started_at"`
	FinishedAt          *time.Time `json:"finished_at,omitempty"`
	Status              string     `json:"status"` // "running", "success", "error"
	TransactionsAdded   int        `json:"transactions_added"`
	TransactionsUpdated int        `json:"transactions_updated"`
	ErrorMessage        string     `json:"error_message,omitempty"`
}

// OAuthState stores an ephemeral, single-use OAuth2 state token bound to a workspace and pending connection.
type OAuthState struct {
	State        string    `json:"state"`
	WorkspaceID  string    `json:"workspace_id"`
	ConnectionID string    `json:"connection_id"`
	ExpiresAt    time.Time `json:"expires_at"`
	CreatedAt    time.Time `json:"created_at"`
}

// EnableBankingApp stores reusable encrypted Enable Banking application credentials per workspace.
// EncryptedPrivateKey is AES-256-GCM encrypted at rest and never exposed in JSON.
type EnableBankingApp struct {
	ID                  string    `json:"id"`
	WorkspaceID         string    `json:"workspace_id"`
	Name                string    `json:"name"`
	AppID               string    `json:"app_id,omitempty"`
	CertificatePEM      string    `json:"certificate_pem,omitempty"`
	EncryptedPrivateKey string    `json:"-"`
	HasPrivateKey       bool      `json:"has_private_key"`
	RedirectURL         string    `json:"redirect_url,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// AccountMergeSuggestion represents a recommended merge from a historical/imported account into a live account.
type AccountMergeSuggestion struct {
	SourceAccount  Account `json:"source_account"`
	TargetAccount  Account `json:"target_account"`
	SourceProvider string  `json:"source_provider"`
	TargetProvider string  `json:"target_provider"`
	SourceTxCount  int     `json:"source_tx_count"`
	TargetTxCount  int     `json:"target_tx_count"`
	MatchReason    string  `json:"match_reason"`
}

// AccountMergeResult reports the outcome (or dry-run preview) of merging two accounts.
type AccountMergeResult struct {
	SourceAccountID          string `json:"source_account_id"`
	TargetAccountID          string `json:"target_account_id"`
	TransactionsMoved        int    `json:"transactions_moved"`
	TransactionsDeduplicated int    `json:"transactions_deduplicated"`
	SourceDeleted            bool   `json:"source_deleted"`
	DryRun                   bool   `json:"dry_run"`
}

// FXRate represents an exact integer-scaled foreign-exchange rate.
// 1 BaseCurrency = (RateMicros / 1_000_000) QuoteCurrency (zero floating-point arithmetic).
type FXRate struct {
	BaseCurrency  string    `json:"base_currency"`
	QuoteCurrency string    `json:"quote_currency"`
	RateMicros    int64     `json:"rate_micros"`
	Source        string    `json:"source"`
	AsOfDate      string    `json:"as_of_date"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// TransactionFilter controls transaction queries.
type TransactionFilter struct {
	WorkspaceID             string
	AccountID               string
	CategoryID              string
	ContractID              string
	PersonID                string
	FromDate                *time.Time
	ToDate                  *time.Time
	Search                  string
	Status                  string
	ExcludeInternalTransfer bool
	Limit                   int
	Offset                  int
	Unlimited               bool
}
