package connector

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Connector defines the strictly read-only (AIS) banking or import adapter contract.
// Core domain logic interacts only with this interface and never with provider payloads.
type Connector interface {
	Provider() string
	Sync(ctx context.Context, cfgJSON []byte, since *time.Time) (*SyncResult, error)
}

// AccountSnapshot is a provider-agnostic account balance snapshot.
type AccountSnapshot struct {
	ExternalID       string
	Name             string
	IBAN             string // raw IBAN from provider; immediately masked & HMAC-hashed before storage
	AccountType      string // checking, savings, card, cash, brokerage_cash
	Currency         string
	BalanceMinor     int64
	BalanceUpdatedAt *time.Time
}

// TransactionSnapshot is a provider-agnostic normalized transaction.
type TransactionSnapshot struct {
	AccountExternalID string
	ExternalID        string
	BookingDate       time.Time
	ValueDate         *time.Time
	AmountMinor       int64
	Currency          string
	CounterpartyName  string
	CounterpartyIBAN  string // masked before persistence
	RemittanceInfo    string
	Status            string // booked, pending
	RawPayload        string // encrypted before persistence
}

// SyncResult holds all normalized data returned by a read-only connector sync.
type SyncResult struct {
	Accounts          []AccountSnapshot
	Transactions      []TransactionSnapshot
	ConsentExpiresAt  *time.Time
	UpdatedConfigJSON []byte
}

// ComputeDedupHash builds a deterministic SHA-256 deduplication key scoped to an account.
// If the provider supplies a stable ExternalID, it is hashed with the account ID;
// otherwise canonical booking fields are hashed for idempotent CSV/XLSX imports.
func ComputeDedupHash(accountID string, tx TransactionSnapshot) string {
	h := sha256.New()
	h.Write([]byte("omerta:tx:v1|"))
	h.Write([]byte(accountID))
	h.Write([]byte("|"))
	if ext := strings.TrimSpace(tx.ExternalID); ext != "" {
		h.Write([]byte("ext:"))
		h.Write([]byte(ext))
	} else {
		h.Write([]byte("fp:"))
		h.Write([]byte(tx.BookingDate.UTC().Format("2006-01-02")))
		h.Write([]byte("|"))
		h.Write([]byte(fmt.Sprintf("%d", tx.AmountMinor)))
		h.Write([]byte("|"))
		h.Write([]byte(strings.ToUpper(strings.TrimSpace(tx.Currency))))
		h.Write([]byte("|"))
		h.Write([]byte(normalizeHashText(tx.CounterpartyName)))
		h.Write([]byte("|"))
		h.Write([]byte(normalizeHashText(tx.RemittanceInfo)))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func normalizeHashText(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}

// Registry maps provider identifiers to registered Connector implementations.
type Registry struct {
	mu         sync.RWMutex
	connectors map[string]Connector
}

// NewRegistry creates an empty connector registry.
func NewRegistry() *Registry {
	return &Registry{connectors: make(map[string]Connector)}
}

// Register adds or replaces a connector implementation by provider name.
func (r *Registry) Register(c Connector) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.connectors[c.Provider()] = c
}

// Get returns a registered connector by provider name.
func (r *Registry) Get(provider string) (Connector, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.connectors[provider]
	return c, ok
}

// Providers returns all registered provider names.
func (r *Registry) Providers() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.connectors))
	for k := range r.connectors {
		out = append(out, k)
	}
	return out
}
