package domain

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// User represents a local Omerta user account.
type User struct {
	ID           string `json:"id"`
	Email        string `json:"email"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"` // "admin" or "user"
	// DisplayName is shown to people the user shares with; see Name.
	DisplayName string `json:"display_name"`
	// DisabledAt blocks sign-in, pairing and tokens while set.
	DisabledAt *time.Time `json:"disabled_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// Name is how other people see the user: the display name, else the part of the email
// before the @ (never the full address).
func (u User) Name() string {
	if n := strings.TrimSpace(u.DisplayName); n != "" {
		return n
	}
	if i := strings.IndexByte(u.Email, '@'); i > 0 {
		return u.Email[:i]
	}
	return "Omerta"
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
	// Role and PersonID describe the caller's membership (filled by listings only).
	Role     string  `json:"role,omitempty"`
	PersonID *string `json:"person_id,omitempty"`
	// How the workspace uses AI, if the instance has a provider.
	AICategories string `json:"ai_categories"` // AIOff, AIClick, AIAuto
	AIQuestions  string `json:"ai_questions"`  // AIOff, AIClick
}

// When an AI function runs: never, when somebody asks for it, or by itself after a sync.
const (
	AIOff   = "off"
	AIClick = "click"
	AIAuto  = "auto"
)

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
	ShortName   string    `json:"short_name,omitempty"`
	Color       string    `json:"color,omitempty"`
	IsShared    bool      `json:"is_shared"`
	CreatedAt   time.Time `json:"created_at"`
}

// WorkspaceMember maps a user to a workspace with a role.
type WorkspaceMember struct {
	WorkspaceID string    `json:"workspace_id"`
	UserID      string    `json:"user_id"`
	Role        string    `json:"role"` // "owner", "editor", "viewer"
	PersonID    *string   `json:"person_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// Workspace roles.
const (
	RoleOwner  = "owner"
	RoleEditor = "editor"
	RoleViewer = "viewer"
)

// ValidRole reports whether r is a workspace role.
func ValidRole(r string) bool { return r == RoleOwner || r == RoleEditor || r == RoleViewer }

// Invite kinds.
const (
	InviteWorkspace     = "workspace"
	InviteShare         = "share"
	InviteServer        = "server"
	InvitePasswordReset = "password_reset"
)

// Access levels of an account share.
const (
	AccessView = "view"
	AccessEdit = "edit"
)

// Invite is a single-use offer to join a workspace, see shared accounts, get an account on
// this server or set a new password. SecretHash is never exposed.
type Invite struct {
	ID          string     `json:"id"`
	Kind        string     `json:"kind"`
	SecretHash  string     `json:"-"`
	WorkspaceID *string    `json:"workspace_id,omitempty"`
	Role        string     `json:"role,omitempty"`
	PersonID    *string    `json:"person_id,omitempty"`
	Access      string     `json:"access,omitempty"`
	AccountIDs  []string   `json:"account_ids,omitempty"`
	UserID      *string    `json:"-"`
	CreatedBy   string     `json:"-"`
	CreatedAt   time.Time  `json:"created_at"`
	ExpiresAt   time.Time  `json:"expires_at"`
	UsedAt      *time.Time `json:"-"`
	RevokedAt   *time.Time `json:"-"`
}

// Member is a workspace member with the user's name.
type Member struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	// Email is only filled for owners and for the member themselves.
	Email    string    `json:"email,omitempty"`
	Role     string    `json:"role"`
	PersonID *string   `json:"person_id,omitempty"`
	JoinedAt time.Time `json:"joined_at"`
}

// SharedAccount is one account of a share with its access level.
type SharedAccount struct {
	AccountID string `json:"account_id"`
	Access    string `json:"access"`
}

// Share lists what one user outside the workspace may see (the owner's side of a share).
// ID is the recipient's user id: there is one share per workspace and recipient.
type Share struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Email     string          `json:"email"`
	Access    string          `json:"access"`
	Accounts  []SharedAccount `json:"accounts"`
	CreatedAt time.Time       `json:"created_at"`
}

// SharedEntry is the recipient's side: one entry per sharing workspace. ID is the
// workspace the accounts live in and works in the workspace routes a share may use.
type SharedEntry struct {
	ID              string   `json:"id"`
	SharedBy        string   `json:"shared_by"`
	Access          string   `json:"access"`
	DefaultCurrency string   `json:"default_currency"`
	AccountIDs      []string `json:"account_ids"`
	EditAccountIDs  []string `json:"edit_account_ids"`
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
	IdentityHash     string     `json:"-"`
	AccountType      string     `json:"account_type"` // "checking", "savings", "card", "credit_card", "wallet", "cash", "brokerage_cash"
	Currency         string     `json:"currency"`
	BalanceMinor     int64      `json:"balance_minor"`
	BalanceUpdatedAt *time.Time `json:"balance_updated_at,omitempty"`
	PersonID         *string    `json:"person_id,omitempty"`
	// BankName is the institution for display (from the connection or the IBAN's bank code).
	BankName string `json:"bank_name,omitempty"`
	// Product is the bank's product name of the account (e.g. a giro account brand).
	Product string `json:"product,omitempty"`
	// Nickname is the user's own label; it wins over every derived name and survives syncs.
	Nickname string `json:"nickname,omitempty"`
	// GroupName is a user-defined group; empty means derived from the account type.
	GroupName string `json:"group_name,omitempty"`
	// Brand is the company a card is co-branded with (derived, read-only); such a card is
	// known by its product name instead of the issuing bank.
	Brand string `json:"brand,omitempty"`
	// BankLogo is the server path of the card brand's or bank's logo, if Omerta has one.
	BankLogo string `json:"bank_logo,omitempty"`
	// Hidden accounts are folded away in overviews but keep syncing and stay in analytics.
	Hidden bool `json:"hidden"`
	// SortOrder is the user's manual order (ascending).
	SortOrder int `json:"sort_order"`
	// LastTransactionAt is the newest booking date (read-only, filled by account listings).
	LastTransactionAt *time.Time `json:"last_transaction_at,omitempty"`
	// LinkedAccountID points at the primary account when this account holds the same real
	// account's data from another source (an import beside the live account). Listings
	// show only the primary, with the history of both.
	LinkedAccountID *string `json:"linked_account_id,omitempty"`
	// LinkLocked means the user split a link; automatic linking leaves the account alone.
	LinkLocked bool `json:"-"`
	// LinkedSources lists the accounts linked into this primary (read-only, filled by listings).
	LinkedSources []LinkedSource `json:"linked_sources,omitempty"`
	// CurrencyParentID groups currency pockets of one bank account (same IBAN, same
	// connection, other currency) under the main pocket (read-only, filled by listings).
	CurrencyParentID *string   `json:"currency_parent_id,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// LinkedSource describes one account linked into a primary account.
type LinkedSource struct {
	AccountID string `json:"account_id"`
	Name      string `json:"name"`
	// Provider is the source's connection provider, e.g. manual_import or enable_banking.
	Provider string `json:"provider"`
	// TransactionCount counts the source's own bookings; HiddenDuplicates those of them
	// hidden because another source holds the same booking.
	TransactionCount int `json:"transaction_count"`
	HiddenDuplicates int `json:"hidden_duplicates"`
}

// Transaction represents a single normalized financial transaction.
// Monetary values are strictly int64 minor units (negative = outflow, positive = inflow).
type Transaction struct {
	ID               string     `json:"id"`
	WorkspaceID      string     `json:"workspace_id"`
	AccountID        string     `json:"account_id"`
	ExternalID       string     `json:"external_id,omitempty"`
	DedupHash        string     `json:"dedup_hash"`
	BookingDate      time.Time  `json:"booking_date"`
	ValueDate        *time.Time `json:"value_date,omitempty"`
	AmountMinor      int64      `json:"amount_minor"`
	Currency         string     `json:"currency"`
	CounterpartyName string     `json:"counterparty_name,omitempty"`
	// MerchantName is a readable form of CounterpartyName for display, if that differs. It is
	// computed, holds the same personal data and must stay out of redacted outputs.
	MerchantName           string `json:"merchant_name,omitempty"`
	CounterpartyIBANMasked string `json:"counterparty_iban_masked,omitempty"`
	// MerchantLogo is the API path of the recognised merchant's logo, if any.
	MerchantLogo   string `json:"merchant_logo,omitempty"`
	RemittanceInfo string `json:"remittance_info,omitempty"`
	// Note is the user's own text; syncs never touch it.
	Note               string  `json:"note,omitempty"`
	Status             string  `json:"status"` // "booked", "pending"
	CategoryID         *string `json:"category_id,omitempty"`
	ContractID         *string `json:"contract_id,omitempty"`
	PersonID           *string `json:"person_id,omitempty"`
	IsInternalTransfer bool    `json:"is_internal_transfer"`
	// DuplicateOf names the booking another source already holds: hidden, unless
	// DuplicateState is "suspect" (visible until the user decides).
	DuplicateOf *string `json:"duplicate_of,omitempty"`
	// DuplicateState is "" (automatic), "suspect", "confirmed" or "kept".
	DuplicateState string `json:"duplicate_state,omitempty"`
	// SourceAccountID is the account the row is stored under; AccountID shows the primary
	// account when the source is linked into one.
	SourceAccountID     string    `json:"-"`
	BatchID             string    `json:"-"`
	RawPayloadEncrypted string    `json:"-"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// MoveResult says what moving accounts to another workspace changes; a preview (DryRun)
// returns the same numbers without changing anything.
type MoveResult struct {
	DryRun       bool `json:"dry_run"`
	Accounts     int  `json:"accounts"`
	Transactions int  `json:"transactions"`
	// Categorized counts moving bookings that keep their category (matched by name).
	Categorized int `json:"categorized"`
	// CategoriesMatched exist in the target already; CategoriesCreated are added there,
	// parents included.
	CategoriesMatched []string `json:"categories_matched"`
	CategoriesCreated []string `json:"categories_created"`
	// ContractsCleared and PersonsCleared count bookings that lose their contract or person;
	// AccountPersonsCleared counts accounts that lose theirs.
	ContractsCleared      int `json:"contracts_cleared"`
	PersonsCleared        int `json:"persons_cleared"`
	AccountPersonsCleared int `json:"account_persons_cleared"`
	// TransfersReopened counts internal transfers, on both sides, that count as income or
	// spending again because their other side ends up in the other workspace.
	TransfersReopened int `json:"transfers_reopened"`
	// SharesEnded counts people who lose access to a moving account.
	SharesEnded int `json:"shares_ended"`
	LinksSplit  int `json:"links_split"`
	// ConnectionMoved reports whether the bank connection moves along.
	ConnectionMoved bool `json:"connection_moved"`
}

// Duplicate states of a transaction.
const (
	DuplicateAuto      = ""
	DuplicateSuspect   = "suspect"
	DuplicateConfirmed = "confirmed"
	DuplicateKept      = "kept"
)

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
	AssignCategoryID     *string `json:"assign_category_id,omitempty"`
	RenameCounterparty   string  `json:"rename_counterparty,omitempty"`
	MarkInternalTransfer *bool   `json:"mark_internal_transfer,omitempty"`
	AssignContractID     *string `json:"assign_contract_id,omitempty"`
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
	MerchantLogo           string     `json:"merchant_logo,omitempty"`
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
	Status                 string     `json:"status"`           // "active", "paused", "cancelled", "dismissed"
	// Kind is "expense" (default) or "income" (salary, pension); AmountMinor stays positive.
	Kind string `json:"kind"`
	// Lapsed is computed on read: an active contract whose payment is long overdue
	// (probably ended). It is left out of totals and forecasts.
	Lapsed    bool      `json:"lapsed,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Contract kinds.
const (
	ContractKindExpense = "expense"
	ContractKindIncome  = "income"
)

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

// Device is a paired mobile app installation with its own revocable bearer token (ADR-0009).
// TokenHash, PublicKey and challenge state are never exposed in JSON.
type Device struct {
	ID                 string     `json:"id"`
	UserID             string     `json:"user_id"`
	Name               string     `json:"name"`
	Platform           string     `json:"platform"` // "ios", "android", "other"
	Model              string     `json:"model"`
	AppVersion         string     `json:"app_version"`
	TokenHash          string     `json:"-"`
	TokenPrefix        string     `json:"token_prefix"`
	PublicKey          string     `json:"-"`
	HasBiometricKey    bool       `json:"has_biometric_key"`
	ChallengeHash      string     `json:"-"`
	ChallengeExpiresAt *time.Time `json:"-"`
	ElevatedUntil      *time.Time `json:"elevated_until,omitempty"`
	LastSeenAt         *time.Time `json:"last_seen_at,omitempty"`
	RevokedAt          *time.Time `json:"revoked_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
}

// DevicePairing is a single-use, short-lived pairing offer (QR secret + short code).
type DevicePairing struct {
	ID         string     `json:"id"`
	UserID     string     `json:"user_id"`
	CodeHash   string     `json:"-"`
	SecretHash string     `json:"-"`
	DeviceID   *string    `json:"device_id,omitempty"`
	ExpiresAt  time.Time  `json:"expires_at"`
	UsedAt     *time.Time `json:"used_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// AuditEvent is an append-only record of a security-relevant action (pairing, revocation, elevation, admin action).
// Detail never contains secrets.
type AuditEvent struct {
	ID          string  `json:"id"`
	UserID      string  `json:"user_id"`
	ActorKind   string  `json:"actor_kind"` // "session", "device", "system"
	DeviceID    *string `json:"device_id,omitempty"`
	WorkspaceID *string `json:"workspace_id,omitempty"`
	Action      string  `json:"action"`
	Detail      string  `json:"detail"`
	// ActorName is filled by the workspace audit listing.
	ActorName string    `json:"actor_name,omitempty"`
	CreatedAt time.Time `json:"created_at"`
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
	DeviceID     *string   `json:"device_id,omitempty"` // set when a paired device initiated the consent (ADR-0009)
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
	// Flow limits to incoming ("income", amount > 0) or outgoing ("expenses") bookings.
	Flow string
	// IncludeDuplicates also returns hidden duplicate bookings (flagged via DuplicateOf).
	IncludeDuplicates bool
	// OnlyDuplicates returns only hidden duplicates and open suspects.
	OnlyDuplicates bool
	// ExactAccount matches AccountID against the stored account only, not linked sources.
	ExactAccount bool
	Limit        int
	Offset       int
	Unlimited    bool
}

// Kinds of ViewSource.
const (
	SourceWorkspace = "workspace"
	SourceShare     = "share"
)

// ViewSource is one source of a combined view: a workspace the user is a member of, or the
// accounts of a workspace shared with them (then without the workspace's name).
type ViewSource struct {
	ID              string `json:"id"` // workspace id
	Kind            string `json:"kind"`
	Name            string `json:"name,omitempty"`
	WorkspaceKind   string `json:"workspace_kind,omitempty"`
	SharedBy        string `json:"shared_by,omitempty"`
	Access          string `json:"access"` // role, or view/edit of a share
	DefaultCurrency string `json:"default_currency"`
}

// CombinedView is a user's saved selection of sources (Plan 18, ADR-0013). It stores no
// financial data and grants no access.
type CombinedView struct {
	ID             string       `json:"id"`
	UserID         string       `json:"-"`
	Name           string       `json:"name"` // empty: clients show "Total"
	TargetCurrency string       `json:"target_currency"`
	Start          bool         `json:"start"`
	SourceIDs      []string     `json:"-"`
	Sources        []ViewSource `json:"sources"` // only those accessible now
	CreatedAt      time.Time    `json:"created_at"`
	UpdatedAt      time.Time    `json:"updated_at"`
}

// TransferSide is a booking as the matching of transfers across sources sees it.
type TransferSide struct {
	ID               string
	SourceID         string
	AccountID        string
	Date             time.Time
	AmountMinor      int64
	Currency         string
	Counterparty     string
	CounterpartyIBAN string // masked
	Text             string
	Flagged          bool // a transfer within its own workspace already
	ContractID       string
}

// TransferDecision is a user's answer to a pair of bookings: a transfer or not.
type TransferDecision struct {
	OutID, InID string
	Confirmed   bool
}
