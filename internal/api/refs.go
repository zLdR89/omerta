package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/zLdR89/omerta/internal/domain"
)

// workspaceRefs are ids a request wants to store. Each must belong to the workspace of the
// route: ids from elsewhere would tie records of two workspaces together.
type workspaceRefs struct {
	category, contract, person, account, security *string
}

// checkRefs answers 400 and returns false when a set id is not part of the workspace.
func (s *Server) checkRefs(w http.ResponseWriter, r *http.Request, wsID string, refs workspaceRefs) bool {
	ctx := r.Context()
	for _, c := range []struct {
		name string
		id   *string
		ok   func(id string) bool
	}{
		{"category_id", refs.category, func(id string) bool { ok, err := s.store.CategoryInWorkspace(ctx, wsID, id); return err == nil && ok }},
		{"contract_id", refs.contract, func(id string) bool { _, err := s.store.GetContract(ctx, wsID, id); return err == nil }},
		{"person_id", refs.person, func(id string) bool { _, err := s.store.GetPerson(ctx, wsID, id); return err == nil }},
		{"account_id", refs.account, func(id string) bool { _, err := s.store.GetAccount(ctx, wsID, id); return err == nil }},
		{"security_id", refs.security, func(id string) bool { _, err := s.store.GetSecurity(ctx, wsID, id); return err == nil }},
	} {
		if c.id == nil || strings.TrimSpace(*c.id) == "" {
			continue
		}
		if !c.ok(strings.TrimSpace(*c.id)) {
			writeError(w, http.StatusBadRequest, c.name+" does not belong to workspace")
			return false
		}
	}
	return true
}

// checkRuleRefs is checkRefs for what a rule assigns and matches on.
func (s *Server) checkRuleRefs(w http.ResponseWriter, r *http.Request, wsID string, conditions, actions json.RawMessage) bool {
	var cond domain.RuleCondition
	var act domain.RuleAction
	if len(conditions) > 0 && json.Unmarshal(conditions, &cond) != nil || len(actions) > 0 && json.Unmarshal(actions, &act) != nil {
		writeError(w, http.StatusBadRequest, "invalid match_conditions or actions")
		return false
	}
	return s.checkRefs(w, r, wsID, workspaceRefs{category: act.AssignCategoryID, contract: act.AssignContractID, account: &cond.AccountID})
}
