package intel

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/store"
)

// EvaluateRule checks whether a transaction matches a deterministic RuleCondition.
func EvaluateRule(tx domain.Transaction, cond domain.RuleCondition) bool {
	if cond.AccountID != "" && tx.AccountID != cond.AccountID {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(cond.Direction)) {
	case "debit":
		if tx.AmountMinor >= 0 {
			return false
		}
	case "credit":
		if tx.AmountMinor <= 0 {
			return false
		}
	}
	if cond.MinAmountMinor != nil && tx.AmountMinor < *cond.MinAmountMinor {
		return false
	}
	if cond.MaxAmountMinor != nil && tx.AmountMinor > *cond.MaxAmountMinor {
		return false
	}
	if cond.CounterpartyContains != "" {
		if !strings.Contains(strings.ToLower(tx.CounterpartyName), strings.ToLower(cond.CounterpartyContains)) {
			return false
		}
	}
	if cond.RemittanceContains != "" {
		if !strings.Contains(strings.ToLower(tx.RemittanceInfo), strings.ToLower(cond.RemittanceContains)) {
			return false
		}
	}
	if cond.CounterpartyRegex != "" {
		re, err := regexp.Compile("(?i)" + cond.CounterpartyRegex)
		if err != nil || !re.MatchString(tx.CounterpartyName) {
			return false
		}
	}
	if cond.RemittanceRegex != "" {
		re, err := regexp.Compile("(?i)" + cond.RemittanceRegex)
		if err != nil || !re.MatchString(tx.RemittanceInfo) {
			return false
		}
	}
	return true
}

// ApplyRules evaluates ordered rules against a single transaction and returns the mutated
// transaction plus whether any field changed.
func ApplyRules(tx domain.Transaction, rules []domain.Rule) (domain.Transaction, bool) {
	changed := false
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		var cond domain.RuleCondition
		if err := json.Unmarshal(r.MatchConditions, &cond); err != nil {
			continue
		}
		if !EvaluateRule(tx, cond) {
			continue
		}
		var act domain.RuleAction
		if err := json.Unmarshal(r.Actions, &act); err != nil {
			continue
		}
		if act.AssignCategoryID != nil && *act.AssignCategoryID != "" {
			if tx.CategoryID == nil || *tx.CategoryID != *act.AssignCategoryID {
				cat := *act.AssignCategoryID
				tx.CategoryID = &cat
				changed = true
			}
		}
		if act.AssignContractID != nil && *act.AssignContractID != "" {
			if tx.ContractID == nil || *tx.ContractID != *act.AssignContractID {
				cid := *act.AssignContractID
				tx.ContractID = &cid
				changed = true
			}
		}
		if act.RenameCounterparty != "" && tx.CounterpartyName != act.RenameCounterparty {
			tx.CounterpartyName = act.RenameCounterparty
			changed = true
		}
		if act.MarkInternalTransfer != nil && tx.IsInternalTransfer != *act.MarkInternalTransfer {
			tx.IsInternalTransfer = *act.MarkInternalTransfer
			changed = true
		}
	}
	return tx, changed
}

// ApplyRulesToWorkspace loads enabled workspace rules and applies them deterministically
// to all workspace transactions, persisting any updates.
func ApplyRulesToWorkspace(ctx context.Context, st *store.Store, workspaceID string) (int, error) {
	rules, err := st.ListRules(ctx, workspaceID)
	if err != nil {
		return 0, err
	}
	if len(rules) == 0 {
		return 0, nil
	}

	txs, err := st.ListTransactions(ctx, domain.TransactionFilter{
		WorkspaceID: workspaceID,
		Unlimited:   true,
	})
	if err != nil {
		return 0, err
	}

	updated := 0
	for _, txItem := range txs {
		next, changed := ApplyRules(txItem, rules)
		if !changed {
			continue
		}
		cp := next.CounterpartyName
		tr := next.IsInternalTransfer
		patch := store.TransactionPatch{ContractID: next.ContractID, CounterpartyName: &cp, IsInternalTransfer: &tr}
		if next.CategoryID != nil && (txItem.CategoryID == nil || *next.CategoryID != *txItem.CategoryID) {
			patch.CategoryID, patch.CategorySource = next.CategoryID, store.CategoryFromRule
		}
		if err := st.UpdateTransactionPatch(ctx, workspaceID, txItem.ID, patch); err != nil {
			return updated, err
		}
		updated++
	}
	return updated, nil
}
