package auth

import (
	"fmt"
	"strings"
)

const (
	ScopeReadAccounts     = "read:accounts"
	ScopeReadTransactions = "read:transactions"
	ScopeReadAnalytics    = "read:analytics"
	ScopeReadContracts    = "read:contracts"
	ScopeReadRules        = "read:rules"
	ScopeReadConnections  = "read:connections"
	ScopeReadAll          = "read:*"
	ScopeSyncTrigger      = "sync:trigger"
	ScopeAdmin            = "admin"
	// ScopeAdminCritical marks admin actions that a paired device may only perform with a
	// fresh biometric elevation (ADR-0009): bank connections, API tokens, backups, pairing
	// and revoking other devices, deleting workspaces. It is never grantable to tokens;
	// browser sessions treat it like ScopeAdmin.
	ScopeAdminCritical = "admin:critical"

	// Write scopes are granted only to paired mobile devices (ADR-0009), never to API/MCP tokens.
	ScopeWriteTransactions = "write:transactions"
	ScopeWriteRules        = "write:rules"
	ScopeWriteBudgets      = "write:budgets"
	// ScopeWriteWorkspace covers the rest of an editor's daily work: contracts, persons and
	// how accounts are named, typed and ordered.
	ScopeWriteWorkspace = "write:workspace"
)

// DeviceScopes is the fixed scope set of a paired mobile device. A device acts with its
// user's workspace role like a browser session; only ScopeAdminCritical routes additionally
// require a short-lived, biometric-confirmed elevation (see Principal.Elevated).
var DeviceScopes = []string{
	ScopeReadAll,
	ScopeSyncTrigger,
	ScopeWriteTransactions,
	ScopeWriteRules,
	ScopeWriteBudgets,
	ScopeWriteWorkspace,
}

var validScopes = map[string]bool{
	ScopeReadAccounts:     true,
	ScopeReadTransactions: true,
	ScopeReadAnalytics:    true,
	ScopeReadContracts:    true,
	ScopeReadRules:        true,
	ScopeReadConnections:  true,
	ScopeReadAll:          true,
	ScopeSyncTrigger:      true,
	ScopeAdmin:            true,
}

// ValidateScopes ensures every requested scope is recognized and non-empty.
func ValidateScopes(scopes []string) ([]string, error) {
	if len(scopes) == 0 {
		return nil, fmt.Errorf("at least one scope is required")
	}
	seen := make(map[string]bool, len(scopes))
	out := make([]string, 0, len(scopes))
	for _, s := range scopes {
		s = strings.TrimSpace(s)
		if !validScopes[s] {
			return nil, fmt.Errorf("unknown scope %q", s)
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out, nil
}

// IsAdminScope reports whether a scope needs the admin (owner) role.
func IsAdminScope(scope string) bool {
	return scope == ScopeAdmin || scope == ScopeAdminCritical
}

// RoleAllows reports whether a workspace role may use routes of a scope: owners everything,
// editors everything but admin scopes, viewers only reads.
func RoleAllows(role, scope string) bool {
	switch role {
	case "owner":
		return true
	case "editor":
		return !IsAdminScope(scope)
	case "viewer":
		return IsReadScope(scope)
	}
	return false
}

// IsReadScope returns true if a scope is strictly read-only.
func IsReadScope(scope string) bool {
	return strings.HasPrefix(scope, "read:")
}

// HasScope checks whether granted scopes satisfy the required scope.
// "admin" covers everything except admin:critical, which no token ever has (ADR-0009);
// "read:*" satisfies any "read:*" scope.
func HasScope(granted []string, required string) bool {
	for _, g := range granted {
		if g == required {
			return true
		}
		if g == ScopeAdmin && required != ScopeAdminCritical {
			return true
		}
		if g == ScopeReadAll && IsReadScope(required) {
			return true
		}
	}
	return false
}

// ValidatePIIMode checks that a token PII redaction mode is allowed.
func ValidatePIIMode(mode string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		return "strict", nil
	}
	switch m {
	case "strict", "balanced", "full":
		return m, nil
	default:
		return "", fmt.Errorf("invalid pii_mode %q: must be strict, balanced, or full", mode)
	}
}
