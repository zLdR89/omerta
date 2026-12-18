package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/domain"
)

type workspaceBackupPayload struct {
	ExportVersion string                 `json:"export_version"`
	ExportedAt    string                 `json:"exported_at"`
	OmertaVersion string                 `json:"omerta_version"`
	Workspace     domain.Workspace       `json:"workspace"`
	Persons       []domain.Person        `json:"persons"`
	Categories    []domain.Category      `json:"categories"`
	Accounts      []domain.Account       `json:"accounts"`
	Transactions  []domain.Transaction   `json:"transactions"`
	Rules         []domain.Rule          `json:"rules"`
	Contracts     []domain.Contract      `json:"contracts"`
	Budgets       []domain.Budget        `json:"budgets"`
	Securities    []domain.Security      `json:"securities"`
	Holdings      []domain.HoldingDetail `json:"holdings"`
}

// RestoreResult reports counts of restored and deduplicated entities during a workspace backup restore.
type RestoreResult struct {
	DryRun              bool `json:"dry_run"`
	PersonsRestored     int  `json:"persons_restored"`
	CategoriesRestored  int  `json:"categories_restored"`
	AccountsRestored    int  `json:"accounts_restored"`
	ContractsRestored   int  `json:"contracts_restored"`
	RulesRestored       int  `json:"rules_restored"`
	BudgetsRestored     int  `json:"budgets_restored"`
	SecuritiesRestored  int  `json:"securities_restored"`
	HoldingsRestored    int  `json:"holdings_restored"`
	TransactionsAdded   int  `json:"transactions_added"`
	TransactionsSkipped int  `json:"transactions_skipped"`
}

// handleImportWorkspaceBackupJSON idempotently restores a secret-free workspace JSON backup
// (produced by GET /export/backup.json) into the target workspace, remapping all foreign IDs.
func (s *Server) handleImportWorkspaceBackupJSON(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p == nil || p.Kind != "session" {
		writeError(w, http.StatusForbidden, "workspace backup restore requires user session")
		return
	}

	wsID := r.PathValue("workspaceId")
	if _, err := s.store.GetWorkspace(r.Context(), wsID); err != nil {
		writeError(w, http.StatusNotFound, "workspace not found")
		return
	}

	dryRun := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("dry_run")), "true")
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, 50<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read backup payload")
		return
	}

	var payload workspaceBackupPayload
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON backup payload")
		return
	}
	if strings.TrimSpace(payload.ExportVersion) != "1.0" {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unsupported export_version %q (expected \"1.0\")", payload.ExportVersion))
		return
	}

	ctx := r.Context()
	res := RestoreResult{DryRun: dryRun}

	// 1. Persons (deduplicate by case-insensitive name)
	existingPersons, _ := s.store.ListPersons(ctx, wsID)
	personByName := make(map[string]string, len(existingPersons))
	for _, ep := range existingPersons {
		personByName[strings.ToLower(strings.TrimSpace(ep.Name))] = ep.ID
	}
	personIDMap := make(map[string]string, len(payload.Persons))
	for _, bp := range payload.Persons {
		key := strings.ToLower(strings.TrimSpace(bp.Name))
		if key == "" {
			continue
		}
		if existingID, ok := personByName[key]; ok {
			personIDMap[bp.ID] = existingID
			continue
		}
		if dryRun {
			personIDMap[bp.ID] = "dry-person:" + key
			personByName[key] = personIDMap[bp.ID]
			res.PersonsRestored++
			continue
		}
		np := &domain.Person{
			WorkspaceID: wsID,
			Name:        strings.TrimSpace(bp.Name),
			Color:       bp.Color,
			IsShared:    bp.IsShared,
		}
		if err := s.store.CreatePerson(ctx, np); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to restore person")
			return
		}
		personIDMap[bp.ID] = np.ID
		personByName[key] = np.ID
		res.PersonsRestored++
	}

	// 2. Categories (deduplicate by case-insensitive name)
	existingCats, _ := s.store.ListCategories(ctx, wsID)
	catByName := make(map[string]string, len(existingCats))
	for _, ec := range existingCats {
		catByName[strings.ToLower(strings.TrimSpace(ec.Name))] = ec.ID
	}
	catIDMap := make(map[string]string, len(payload.Categories))
	for _, bc := range payload.Categories {
		key := strings.ToLower(strings.TrimSpace(bc.Name))
		if key == "" {
			continue
		}
		if existingID, ok := catByName[key]; ok {
			catIDMap[bc.ID] = existingID
			continue
		}
		if dryRun {
			catIDMap[bc.ID] = "dry-cat:" + key
			catByName[key] = catIDMap[bc.ID]
			res.CategoriesRestored++
			continue
		}
		nc := &domain.Category{
			WorkspaceID: wsID,
			Name:        strings.TrimSpace(bc.Name),
			Icon:        bc.Icon,
			Color:       bc.Color,
			IsSystem:    bc.IsSystem,
		}
		if err := s.store.CreateCategory(ctx, nc); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to restore category")
			return
		}
		catIDMap[bc.ID] = nc.ID
		catByName[key] = nc.ID
		res.CategoriesRestored++
	}

	// 3. Accounts (deduplicate by name + currency + iban_masked, creating a manual_import connection if needed)
	existingAccts, _ := s.store.ListAccounts(ctx, wsID)
	acctBySig := make(map[string]string, len(existingAccts))
	for _, ea := range existingAccts {
		acctBySig[accountRestoreSig(ea)] = ea.ID
	}
	acctIDMap := make(map[string]string, len(payload.Accounts))
	var restoreConnID string
	ensureRestoreConn := func() (string, error) {
		if restoreConnID != "" {
			return restoreConnID, nil
		}
		conns, _ := s.store.ListConnections(ctx, wsID)
		for _, c := range conns {
			if c.Provider == "manual_import" && c.Name == "JSON Backup Restore" {
				restoreConnID = c.ID
				return restoreConnID, nil
			}
		}
		c := &domain.Connection{
			WorkspaceID: wsID,
			Provider:    "manual_import",
			Name:        "JSON Backup Restore",
			Status:      "active",
		}
		if err := s.store.CreateConnection(ctx, c); err != nil {
			return "", err
		}
		restoreConnID = c.ID
		return restoreConnID, nil
	}

	for idx, ba := range payload.Accounts {
		sig := accountRestoreSig(ba)
		if existingID, ok := acctBySig[sig]; ok {
			acctIDMap[ba.ID] = existingID
			continue
		}
		if dryRun {
			acctIDMap[ba.ID] = fmt.Sprintf("dry-acct:%d", idx)
			acctBySig[sig] = acctIDMap[ba.ID]
			res.AccountsRestored++
			continue
		}
		connID, err := ensureRestoreConn()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create restore connection")
			return
		}
		extID := strings.TrimSpace(ba.ExternalID)
		if extID == "" {
			extID = fmt.Sprintf("backup-acct-%d", idx+1)
		}
		cur := ba.Currency
		if cur == "" {
			cur = "EUR"
		}
		na := &domain.Account{
			WorkspaceID:      wsID,
			ConnectionID:     connID,
			ExternalID:       extID,
			Name:             ba.Name,
			IBANMasked:       ba.IBANMasked,
			AccountType:      ba.AccountType,
			Currency:         cur,
			BalanceMinor:     ba.BalanceMinor,
			BalanceUpdatedAt: ba.BalanceUpdatedAt,
			PersonID:         remapOptionalID(ba.PersonID, personIDMap),
		}
		if err := s.store.UpsertAccount(ctx, na); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to restore account")
			return
		}
		acctIDMap[ba.ID] = na.ID
		acctBySig[sig] = na.ID
		res.AccountsRestored++
	}

	// 4. Contracts (deduplicate by provider + currency + amount + interval)
	existingContracts, _ := s.store.ListContracts(ctx, wsID)
	contractBySig := make(map[string]string, len(existingContracts))
	for _, ec := range existingContracts {
		contractBySig[contractRestoreSig(ec)] = ec.ID
	}
	contractIDMap := make(map[string]string, len(payload.Contracts))
	for idx, bc := range payload.Contracts {
		sig := contractRestoreSig(bc)
		if existingID, ok := contractBySig[sig]; ok {
			contractIDMap[bc.ID] = existingID
			continue
		}
		if dryRun {
			contractIDMap[bc.ID] = fmt.Sprintf("dry-contract:%d", idx)
			contractBySig[sig] = contractIDMap[bc.ID]
			res.ContractsRestored++
			continue
		}
		nc := &domain.Contract{
			WorkspaceID:            wsID,
			Name:                   bc.Name,
			ProviderName:           bc.ProviderName,
			CategoryID:             remapOptionalID(bc.CategoryID, catIDMap),
			PersonID:               remapOptionalID(bc.PersonID, personIDMap),
			AmountMinor:            bc.AmountMinor,
			PreviousAmountMinor:    bc.PreviousAmountMinor,
			Currency:               bc.Currency,
			Interval:               bc.Interval,
			IntervalDays:           bc.IntervalDays,
			NextDueDate:            bc.NextDueDate,
			CancellationNoticeDays: bc.CancellationNoticeDays,
			RenewalDate:            bc.RenewalDate,
			ConfidenceScore:        bc.ConfidenceScore,
			DetectionSource:        bc.DetectionSource,
			Status:                 bc.Status,
		}
		if err := s.store.CreateContract(ctx, nc); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to restore contract")
			return
		}
		contractIDMap[bc.ID] = nc.ID
		contractBySig[sig] = nc.ID
		res.ContractsRestored++
	}

	// 5. Rules (deduplicate by case-insensitive name, remapping assign_category_id & account_id)
	existingRules, _ := s.store.ListRules(ctx, wsID)
	ruleByName := make(map[string]bool, len(existingRules))
	for _, er := range existingRules {
		ruleByName[strings.ToLower(strings.TrimSpace(er.Name))] = true
	}
	for _, br := range payload.Rules {
		key := strings.ToLower(strings.TrimSpace(br.Name))
		if key == "" || ruleByName[key] {
			continue
		}
		ruleByName[key] = true
		if dryRun {
			res.RulesRestored++
			continue
		}
		var cond domain.RuleCondition
		_ = json.Unmarshal(br.MatchConditions, &cond)
		if cond.AccountID != "" {
			if mapped, ok := acctIDMap[cond.AccountID]; ok {
				cond.AccountID = mapped
			}
		}
		var act domain.RuleAction
		_ = json.Unmarshal(br.Actions, &act)
		act.AssignCategoryID = remapOptionalID(act.AssignCategoryID, catIDMap)
		act.AssignContractID = remapOptionalID(act.AssignContractID, contractIDMap)

		condBytes, _ := json.Marshal(cond)
		actBytes, _ := json.Marshal(act)
		nr := &domain.Rule{
			WorkspaceID:     wsID,
			Name:            br.Name,
			Priority:        br.Priority,
			Enabled:         br.Enabled,
			MatchConditions: condBytes,
			Actions:         actBytes,
		}
		if err := s.store.CreateRule(ctx, nr); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to restore rule")
			return
		}
		res.RulesRestored++
	}

	// 6. Budgets (deduplicate by mapped category + person + period + currency)
	existingBudgets, _ := s.store.ListBudgets(ctx, wsID, "")
	budgetBySig := make(map[string]bool, len(existingBudgets))
	for _, eb := range existingBudgets {
		budgetBySig[budgetRestoreSig(eb.CategoryID, eb.PersonID, eb.Period, eb.Currency)] = true
	}
	for _, bb := range payload.Budgets {
		mappedCat := catIDMap[bb.CategoryID]
		if mappedCat == "" {
			continue
		}
		mappedPerson := remapOptionalID(bb.PersonID, personIDMap)
		sig := budgetRestoreSig(mappedCat, mappedPerson, bb.Period, bb.Currency)
		if budgetBySig[sig] {
			continue
		}
		budgetBySig[sig] = true
		if dryRun {
			res.BudgetsRestored++
			continue
		}
		nb := &domain.Budget{
			WorkspaceID:       wsID,
			CategoryID:        mappedCat,
			PersonID:          mappedPerson,
			Period:            bb.Period,
			LimitMinor:        bb.LimitMinor,
			Currency:          bb.Currency,
			AlertThresholdPct: bb.AlertThresholdPct,
		}
		if err := s.store.CreateBudget(ctx, nb); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to restore budget")
			return
		}
		res.BudgetsRestored++
	}

	// 7. Securities & Holdings (idempotent upsert by ISIN)
	secIDMap := make(map[string]string, len(payload.Securities))
	for idx, bs := range payload.Securities {
		if strings.TrimSpace(bs.ISIN) == "" {
			continue
		}
		if dryRun {
			secIDMap[bs.ID] = fmt.Sprintf("dry-sec:%d", idx)
			res.SecuritiesRestored++
			continue
		}
		ns := &domain.Security{
			WorkspaceID:    wsID,
			ISIN:           bs.ISIN,
			Ticker:         bs.Ticker,
			Name:           bs.Name,
			AssetClass:     bs.AssetClass,
			Currency:       bs.Currency,
			LastPriceMinor: bs.LastPriceMinor,
			PriceUpdatedAt: bs.PriceUpdatedAt,
		}
		if err := s.store.UpsertSecurity(ctx, ns); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to restore security")
			return
		}
		secIDMap[bs.ID] = ns.ID
		res.SecuritiesRestored++
	}

	for _, bh := range payload.Holdings {
		mappedSec := secIDMap[bh.SecurityID]
		if mappedSec == "" && strings.TrimSpace(bh.ISIN) != "" && !dryRun {
			ns := &domain.Security{
				WorkspaceID:    wsID,
				ISIN:           bh.ISIN,
				Ticker:         bh.Ticker,
				Name:           bh.SecurityName,
				AssetClass:     bh.AssetClass,
				Currency:       bh.Currency,
				LastPriceMinor: bh.LastPriceMinor,
			}
			if err := s.store.UpsertSecurity(ctx, ns); err == nil {
				mappedSec = ns.ID
			}
		}
		if mappedSec == "" || bh.QuantityMicros <= 0 {
			continue
		}
		if dryRun {
			res.HoldingsRestored++
			continue
		}
		nh := &domain.Holding{
			WorkspaceID:      wsID,
			AccountID:        remapOptionalID(bh.AccountID, acctIDMap),
			PersonID:         remapOptionalID(bh.PersonID, personIDMap),
			SecurityID:       mappedSec,
			QuantityMicros:   bh.QuantityMicros,
			AvgCostMinor:     bh.AvgCostMinor,
			MarketValueMinor: bh.MarketValueMinor,
			Currency:         bh.Currency,
			Source:           bh.Source,
		}
		if err := s.store.UpsertHoldingBySecurity(ctx, nh); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to restore holding")
			return
		}
		res.HoldingsRestored++
	}

	// 8. Transactions (idempotent via dedup_hash)
	existingTxs, _ := s.store.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: wsID, Unlimited: true})
	existingHashes := make(map[string]bool, len(existingTxs))
	for _, et := range existingTxs {
		existingHashes[et.AccountID+"|"+et.DedupHash] = true
	}

	for _, bt := range payload.Transactions {
		mappedAcct := acctIDMap[bt.AccountID]
		if mappedAcct == "" {
			res.TransactionsSkipped++
			continue
		}
		hashKey := mappedAcct + "|" + bt.DedupHash
		if existingHashes[hashKey] {
			res.TransactionsSkipped++
			continue
		}
		existingHashes[hashKey] = true
		if dryRun {
			res.TransactionsAdded++
			continue
		}
		nt := &domain.Transaction{
			WorkspaceID:            wsID,
			AccountID:              mappedAcct,
			ExternalID:             bt.ExternalID,
			DedupHash:              bt.DedupHash,
			BookingDate:            bt.BookingDate.UTC(),
			ValueDate:              bt.ValueDate,
			AmountMinor:            bt.AmountMinor,
			Currency:               bt.Currency,
			CounterpartyName:       bt.CounterpartyName,
			CounterpartyIBANMasked: bt.CounterpartyIBANMasked,
			RemittanceInfo:         bt.RemittanceInfo,
			Status:                 bt.Status,
			CategoryID:             remapOptionalID(bt.CategoryID, catIDMap),
			ContractID:             remapOptionalID(bt.ContractID, contractIDMap),
			PersonID:               remapOptionalID(bt.PersonID, personIDMap),
			IsInternalTransfer:     bt.IsInternalTransfer,
		}
		created, err := s.store.UpsertTransaction(ctx, nt)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to restore transaction")
			return
		}
		if created {
			res.TransactionsAdded++
		} else {
			res.TransactionsSkipped++
		}
	}

	writeJSON(w, http.StatusOK, res)
}

func remapOptionalID(orig *string, mapping map[string]string) *string {
	if orig == nil || strings.TrimSpace(*orig) == "" {
		return nil
	}
	if mapped, ok := mapping[*orig]; ok && mapped != "" {
		v := mapped
		return &v
	}
	return nil
}

func accountRestoreSig(a domain.Account) string {
	return strings.ToLower(strings.TrimSpace(a.Name)) + "|" + strings.ToUpper(strings.TrimSpace(a.Currency)) + "|" + strings.TrimSpace(a.IBANMasked)
}

func contractRestoreSig(c domain.Contract) string {
	return fmt.Sprintf("%s|%s|%d|%s", strings.ToLower(strings.TrimSpace(c.ProviderName)), strings.ToUpper(strings.TrimSpace(c.Currency)), c.AmountMinor, strings.ToLower(strings.TrimSpace(c.Interval)))
}

func budgetRestoreSig(catID string, personID *string, period, currency string) string {
	p := ""
	if personID != nil {
		p = *personID
	}
	return catID + "|" + p + "|" + strings.ToLower(strings.TrimSpace(period)) + "|" + strings.ToUpper(strings.TrimSpace(currency))
}
