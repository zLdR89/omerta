package store

import (
	"context"
	"errors"
	"strings"
)

// AccountScope limits every read and write made with a context to the listed accounts
// (Plan 17, ADR-0012). It backs account shares: the API attaches it once per request and
// the queries below it filter by themselves, so a handler cannot forget to.
type AccountScope struct {
	// AccountIDs are the shared (primary) accounts; sources linked into them are included.
	AccountIDs []string
	// Edit marks the accounts whose bookings may be changed.
	Edit map[string]bool
}

// ErrOutOfScope is returned by queries that account shares never reach.
var ErrOutOfScope = errors.New("not available for shared accounts")

type accountScopeKey struct{}

// WithAccountScope attaches an account scope to ctx.
func WithAccountScope(ctx context.Context, sc *AccountScope) context.Context {
	return context.WithValue(ctx, accountScopeKey{}, sc)
}

// AccountScopeFrom returns the account scope of ctx, or nil for full workspace access.
func AccountScopeFrom(ctx context.Context) *AccountScope {
	sc, _ := ctx.Value(accountScopeKey{}).(*AccountScope)
	return sc
}

// txAccountExpr is the primary account of a booking (alias t) joined to its account (alias a).
const txAccountExpr = "COALESCE(a.linked_account_id, t.account_id)"

// scopeCondition returns a condition limiting expr to the scope's accounts, or "" without a
// scope. A scope without accounts matches nothing.
func scopeCondition(ctx context.Context, expr string) (string, []any) {
	sc := AccountScopeFrom(ctx)
	if sc == nil {
		return "", nil
	}
	if len(sc.AccountIDs) == 0 {
		return "1 = 0", nil
	}
	args := make([]any, len(sc.AccountIDs))
	for i, id := range sc.AccountIDs {
		args[i] = id
	}
	return expr + " IN (?" + strings.Repeat(", ?", len(args)-1) + ")", args
}

// scopedUse returns a condition that column (a category, contract or person id) is used by a
// booking in scope. col is the column of transactions holding the reference.
func scopedUse(ctx context.Context, column, col string) (string, []any) {
	cond, args := scopeCondition(ctx, txAccountExpr)
	if cond == "" {
		return "", nil
	}
	return column + ` IN (SELECT t.` + col + ` FROM transactions t JOIN accounts a ON a.id = t.account_id
		WHERE t.` + col + ` IS NOT NULL AND ` + cond + `)`, args
}

func outOfScope(ctx context.Context) error {
	if AccountScopeFrom(ctx) != nil {
		return ErrOutOfScope
	}
	return nil
}
