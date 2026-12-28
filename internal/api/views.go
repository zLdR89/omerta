package api

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/fx"
	"github.com/zLdR89/omerta/internal/intel"
	"github.com/zLdR89/omerta/internal/store"
)

// Combined views (Plan 18, ADR-0013) show several workspaces and shares together. They read
// only: every request checks each source again and reads it with the rights the user has
// there now. Money is converted to the view's target currency.

const (
	maxViews       = 20
	maxViewSources = 50
	maxViewName    = 60
)

type viewHandler func(w http.ResponseWriter, r *http.Request, userID string)

// viewUser admits signed-in people only: a view reaches across workspaces, tokens do not.
func (s *Server) viewUser(next viewHandler) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.PrincipalFromContext(r.Context())
		if s.allowUserPrincipal(w, r, p, userAny) {
			next(w, r, p.UserID)
		}
	})
}

// withSources fills the sources the user may see now and leaves out the others.
func withSources(v *domain.CombinedView, access map[string]domain.ViewSource) {
	v.Sources = []domain.ViewSource{}
	for _, id := range v.SourceIDs {
		if src, ok := access[id]; ok {
			v.Sources = append(v.Sources, src)
		}
	}
}

func (s *Server) handleListViews(w http.ResponseWriter, r *http.Request, userID string) {
	views, err := s.store.ListCombinedViews(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list views")
		return
	}
	access, err := s.store.AccessibleSources(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list views")
		return
	}
	for i := range views {
		withSources(&views[i], access)
	}
	writeJSON(w, http.StatusOK, map[string]any{"views": views})
}

func (s *Server) handleCreateView(w http.ResponseWriter, r *http.Request, userID string) {
	views, err := s.store.ListCombinedViews(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list views")
		return
	}
	if len(views) >= maxViews {
		writeError(w, http.StatusConflict, "too many views")
		return
	}
	s.saveView(w, r, &domain.CombinedView{UserID: userID}, http.StatusCreated)
}

func (s *Server) handleUpdateView(w http.ResponseWriter, r *http.Request, userID string) {
	v, err := s.store.GetCombinedView(r.Context(), userID, r.PathValue("viewId"))
	if err != nil {
		writeViewError(w, err)
		return
	}
	s.saveView(w, r, v, http.StatusOK)
}

func (s *Server) saveView(w http.ResponseWriter, r *http.Request, v *domain.CombinedView, status int) {
	var req struct {
		Name           string   `json:"name"`
		TargetCurrency string   `json:"target_currency"`
		Start          bool     `json:"start"`
		SourceIDs      []string `json:"source_ids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	v.Name, v.Start = strings.TrimSpace(req.Name), req.Start
	if utf8.RuneCountInString(v.Name) > maxViewName {
		writeError(w, http.StatusBadRequest, "name must be at most 60 characters")
		return
	}
	if len(req.SourceIDs) == 0 || len(req.SourceIDs) > maxViewSources {
		writeError(w, http.StatusBadRequest, "pick between 1 and 50 sources")
		return
	}
	access, err := s.store.AccessibleSources(r.Context(), v.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load sources")
		return
	}
	v.SourceIDs = nil
	for _, id := range req.SourceIDs {
		src, ok := access[id]
		if !ok {
			writeError(w, http.StatusBadRequest, "a source is not available to you")
			return
		}
		if v.TargetCurrency == "" {
			v.TargetCurrency = src.DefaultCurrency
		}
		if !slices.Contains(v.SourceIDs, id) {
			v.SourceIDs = append(v.SourceIDs, id)
		}
	}
	if strings.TrimSpace(req.TargetCurrency) != "" {
		if v.TargetCurrency, err = domain.NormalizeCurrency(req.TargetCurrency); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if err := s.store.SaveCombinedView(r.Context(), v); err != nil {
		writeViewError(w, err)
		return
	}
	withSources(v, access)
	writeJSON(w, status, v)
}

func (s *Server) handleDeleteView(w http.ResponseWriter, r *http.Request, userID string) {
	if err := s.store.DeleteCombinedView(r.Context(), userID, r.PathValue("viewId")); err != nil {
		writeViewError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func writeViewError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "view not found")
		return
	}
	writeError(w, http.StatusInternalServerError, "failed to load the combined view")
}

// openView is a view opened for one request.
type openView struct {
	domain.CombinedView
	ctx   map[string]context.Context // per source, limited to what the user may read
	rates []domain.FXRate
	// categories by source category id; merged ones share a key.
	categories map[string]viewCategory
	missing    map[string]bool // currencies without an exchange rate
	match      intel.TransferMatch
	partners   map[string]viewPartner // by id of a matched booking
	transfers  map[string]bool        // contracts that only move money between sources
}

// viewPartner is the other booking of a matched transfer.
type viewPartner struct {
	SourceID      string `json:"source_id"`
	TransactionID string `json:"transaction_id"`
	Reason        string `json:"reason"`
}

// viewCategory is a category merged across sources by its name.
type viewCategory struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Icon  string `json:"icon,omitempty"`
	Color string `json:"color,omitempty"`
}

func categoryKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

func (s *Server) openView(ctx context.Context, userID, viewID string) (*openView, error) {
	v, err := s.store.GetCombinedView(ctx, userID, viewID)
	if err != nil {
		return nil, err
	}
	access, err := s.store.AccessibleSources(ctx, userID)
	if err != nil {
		return nil, err
	}
	withSources(v, access)
	o := &openView{CombinedView: *v, ctx: map[string]context.Context{}, categories: map[string]viewCategory{}, missing: map[string]bool{}}
	if o.rates, err = s.store.ListFXRates(ctx); err != nil {
		return nil, err
	}
	merged := map[string]viewCategory{}
	open := o.Sources[:0]
	for _, src := range o.Sources {
		sctx, err := s.store.SourceContext(ctx, src.ID, userID)
		if errors.Is(err, store.ErrNotFound) {
			continue // lost since the list above
		}
		if err != nil {
			return nil, err
		}
		open = append(open, src)
		o.ctx[src.ID] = sctx
		cats, err := s.store.ListCategories(sctx, src.ID)
		if err != nil {
			return nil, err
		}
		for _, c := range cats {
			key := categoryKey(c.Name)
			if _, ok := merged[key]; !ok {
				merged[key] = viewCategory{Key: key, Name: strings.TrimSpace(c.Name), Icon: c.Icon, Color: c.Color}
			}
			o.categories[c.ID] = merged[key]
		}
	}
	o.Sources = open
	return o, s.matchTransfers(ctx, o)
}

// matchTransfers computes the transfers between the sources the view shows right now.
func (s *Server) matchTransfers(ctx context.Context, o *openView) error {
	o.partners, o.transfers = map[string]viewPartner{}, map[string]bool{}
	if len(o.Sources) < 2 {
		return nil
	}
	var sides []domain.TransferSide
	known := map[string]intel.TransferSource{}
	for _, src := range o.Sources {
		sctx := o.ctx[src.ID]
		list, err := s.store.ListTransferSides(sctx, src.ID)
		if err != nil {
			return err
		}
		sides = append(sides, list...)
		k := intel.TransferSource{IBANs: map[string]string{}}
		accts, err := s.store.ListAccounts(sctx, src.ID)
		if err != nil {
			return err
		}
		for _, a := range accts {
			k.IBANs[a.ID] = a.IBANMasked
		}
		persons, err := s.store.ListPersons(sctx, src.ID)
		if err != nil {
			return err
		}
		for _, p := range persons {
			k.Names = append(k.Names, p.Name)
		}
		if src.Kind == domain.SourceShare {
			k.Names = append(k.Names, src.SharedBy)
		} else {
			members, err := s.store.ListMembers(sctx, src.ID)
			if err != nil {
				return err
			}
			for _, m := range members {
				k.Names = append(k.Names, m.Name)
			}
		}
		known[src.ID] = k
	}
	decisions, err := s.store.ListTransferDecisions(ctx, o.UserID)
	if err != nil {
		return err
	}
	o.match = intel.MatchTransfers(sides, known, decisions)
	for _, p := range o.match.Matched {
		o.partners[p.Out.ID] = viewPartner{p.In.SourceID, p.In.ID, p.Reason}
		o.partners[p.In.ID] = viewPartner{p.Out.SourceID, p.Out.ID, p.Reason}
	}
	for _, side := range sides { // oldest first: the latest booking of a contract decides
		if side.ContractID != "" {
			_, matched := o.partners[side.ID]
			o.transfers[side.ContractID] = matched
		}
	}
	return nil
}

func (o *openView) category(id *string) *viewCategory {
	if id == nil {
		return nil
	}
	if c, ok := o.categories[*id]; ok {
		return &c
	}
	return nil
}

// convert returns amount in the target currency; without a rate it notes the currency.
func (o *openView) convert(amount int64, currency string) (int64, bool) {
	out, ok := fx.ConvertMinor(amount, currency, o.TargetCurrency, o.rates)
	if !ok {
		o.missing[strings.ToUpper(strings.TrimSpace(currency))] = true
	}
	return out, ok
}

func (o *openView) missingCurrencies() []string {
	out := []string{}
	for c := range o.missing {
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}

type viewAccount struct {
	SourceID string         `json:"source_id"`
	Account  domain.Account `json:"account"`
}

func (s *Server) viewAccounts(o *openView) ([]viewAccount, error) {
	out := []viewAccount{}
	for _, src := range o.Sources {
		accts, err := s.store.ListAccounts(o.ctx[src.ID], src.ID)
		if err != nil {
			return nil, err
		}
		for _, a := range accts {
			out = append(out, viewAccount{src.ID, a})
		}
	}
	return out, nil
}

func (s *Server) handleViewAccounts(w http.ResponseWriter, r *http.Request, userID string) {
	o, err := s.openView(r.Context(), userID, r.PathValue("viewId"))
	if err != nil {
		writeViewError(w, err)
		return
	}
	accts, err := s.viewAccounts(o)
	if err != nil {
		writeViewError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": accts})
}

type viewTransaction struct {
	SourceID    string             `json:"source_id"`
	Transaction domain.Transaction `json:"transaction"`
	Category    *viewCategory      `json:"category,omitempty"`
	// Transfer is true for transfers within the source and for those matched in this view.
	Transfer bool `json:"transfer"`
	// Partner is the matched booking in another source.
	Partner *viewPartner `json:"partner,omitempty"`
}

func (o *openView) transaction(sourceID string, t domain.Transaction) viewTransaction {
	out := viewTransaction{SourceID: sourceID, Transaction: t, Category: o.category(t.CategoryID), Transfer: t.IsInternalTransfer}
	if p, ok := o.partners[t.ID]; ok {
		out.Transfer, out.Partner = true, &p
	}
	return out
}

// viewTransactions lists the bookings of every source that match f, newest first.
func (s *Server) viewTransactions(o *openView, f domain.TransactionFilter) ([]viewTransaction, error) {
	out := []viewTransaction{}
	for _, src := range o.Sources {
		f.WorkspaceID = src.ID
		txs, err := s.store.ListTransactions(o.ctx[src.ID], f)
		if err != nil {
			return nil, err
		}
		for _, t := range txs {
			out = append(out, o.transaction(src.ID, t))
		}
	}
	slices.SortStableFunc(out, func(a, b viewTransaction) int {
		return cmp.Or(b.Transaction.BookingDate.Compare(a.Transaction.BookingDate),
			b.Transaction.CreatedAt.Compare(a.Transaction.CreatedAt), cmp.Compare(b.Transaction.ID, a.Transaction.ID))
	})
	return out, nil
}

func (s *Server) handleViewTransactions(w http.ResponseWriter, r *http.Request, userID string) {
	o, err := s.openView(r.Context(), userID, r.PathValue("viewId"))
	if err != nil {
		writeViewError(w, err)
		return
	}
	q := r.URL.Query()
	f := domain.TransactionFilter{AccountID: q.Get("account_id"), Search: q.Get("search"), Flow: q.Get("flow")}
	if t, err := time.Parse("2006-01-02", q.Get("from")); err == nil {
		f.FromDate = &t
	}
	if t, err := time.Parse("2006-01-02", q.Get("to")); err == nil {
		end := t.Add(24*time.Hour - time.Nanosecond)
		f.ToDate = &end
	}
	limit, offset := 100, 0
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 {
		limit = min(n, 500)
	}
	if n, err := strconv.Atoi(q.Get("offset")); err == nil && n > 0 {
		offset = n
	}
	if id := q.Get("source_id"); id != "" {
		o.Sources = slices.DeleteFunc(o.Sources, func(src domain.ViewSource) bool { return src.ID != id })
	}
	// Category and transfers are the view's own, not columns, so they are filtered here.
	category, noTransfers := categoryKey(q.Get("category")), q.Get("exclude_transfers") == "true"
	inGo := category != "" || noTransfers
	f.Limit = offset + limit
	f.Unlimited = inGo || f.Limit > 1000
	list, err := s.viewTransactions(o, f)
	if err != nil {
		writeViewError(w, err)
		return
	}
	if inGo {
		list = slices.DeleteFunc(list, func(t viewTransaction) bool {
			key := "uncategorized"
			if t.Category != nil {
				key = t.Category.Key
			}
			return noTransfers && t.Transfer || category != "" && category != key
		})
	}
	total := len(list)
	if !f.Unlimited {
		total = 0
		for _, src := range o.Sources {
			f.WorkspaceID = src.ID
			n, err := s.store.CountTransactions(o.ctx[src.ID], f)
			if err != nil {
				writeViewError(w, err)
				return
			}
			total += n
		}
	}
	from := min(offset, len(list))
	writeJSON(w, http.StatusOK, map[string]any{
		"transactions": list[from:min(from+limit, len(list))], "total": total, "limit": limit, "offset": offset,
	})
}

type viewContract struct {
	SourceID string          `json:"source_id"`
	Contract domain.Contract `json:"contract"`
	Category *viewCategory   `json:"category,omitempty"`
	// MonthlyMinor is the amount per month in the target currency (0 without a rate).
	MonthlyMinor int64 `json:"monthly_minor"`
	// Transfer contracts only move money between sources and stay out of the totals.
	Transfer bool `json:"transfer"`
}

func (s *Server) handleViewContracts(w http.ResponseWriter, r *http.Request, userID string) {
	o, err := s.openView(r.Context(), userID, r.PathValue("viewId"))
	if err != nil {
		writeViewError(w, err)
		return
	}
	now := time.Now().UTC()
	list := []viewContract{}
	var expenses, income int64
	for _, src := range o.Sources {
		contracts, err := s.store.ListContracts(o.ctx[src.ID], src.ID)
		if err != nil {
			writeViewError(w, err)
			return
		}
		for _, c := range contracts {
			c.Lapsed = intel.ContractLapsed(c, now)
			vc := viewContract{SourceID: src.ID, Contract: c, Category: o.category(c.CategoryID), Transfer: o.transfers[c.ID]}
			vc.MonthlyMinor, _ = o.convert(intel.MonthlyMinor(c), c.Currency)
			if intel.ContractCounts(c, now) && !vc.Transfer {
				if c.Kind == domain.ContractKindIncome {
					income += vc.MonthlyMinor
				} else {
					expenses += vc.MonthlyMinor
				}
			}
			list = append(list, vc)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"contracts": list, "target_currency": o.TargetCurrency, "missing_currencies": o.missingCurrencies(),
		"monthly_expenses_minor": expenses, "monthly_income_minor": income,
	})
}

// handleViewForecast is the workspace forecast over all sources, in the target currency.
// Contracts that only move money between the sources are neither costs nor income here.
func (s *Server) handleViewForecast(w http.ResponseWriter, r *http.Request, userID string) {
	o, err := s.openView(r.Context(), userID, r.PathValue("viewId"))
	if err != nil {
		writeViewError(w, err)
		return
	}
	horizon, _ := strconv.Atoi(r.URL.Query().Get("horizon_days")) // 0 means the default
	accts, err := s.viewAccounts(o)
	if err != nil {
		writeViewError(w, err)
		return
	}
	// One entry in the target currency, also for a view without accounts.
	accounts := []domain.Account{{Currency: o.TargetCurrency}}
	for _, va := range accts {
		if bal, ok := o.convert(va.Account.BalanceMinor, va.Account.Currency); ok {
			accounts = append(accounts, domain.Account{BalanceMinor: bal, Currency: o.TargetCurrency})
		}
	}
	var contracts []domain.Contract
	for _, src := range o.Sources {
		list, err := s.store.ListContracts(o.ctx[src.ID], src.ID)
		if err != nil {
			writeViewError(w, err)
			return
		}
		for _, c := range list {
			if o.transfers[c.ID] {
				continue
			}
			if amount, ok := o.convert(c.AmountMinor, c.Currency); ok {
				c.AmountMinor, c.Currency = amount, o.TargetCurrency
				contracts = append(contracts, c)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"forecast":           intel.ComputeCashflowForecast(accounts, contracts, time.Now().UTC(), horizon)[0],
		"missing_currencies": o.missingCurrencies(),
	})
}

// viewSourceTotal is what one source adds to the total, in the target currency.
type viewSourceTotal struct {
	SourceID       string `json:"source_id"`
	CashMinor      int64  `json:"cash_minor"`
	PortfolioMinor int64  `json:"portfolio_minor"`
	TotalMinor     int64  `json:"total_minor"`
	AccountsCount  int    `json:"accounts_count"`
}

func (s *Server) handleViewSummary(w http.ResponseWriter, r *http.Request, userID string) {
	o, err := s.openView(r.Context(), userID, r.PathValue("viewId"))
	if err != nil {
		writeViewError(w, err)
		return
	}
	months := 12
	if n, err := strconv.Atoi(r.URL.Query().Get("months")); err == nil && n > 0 && n <= 60 {
		months = n
	}
	now := time.Now().UTC()

	perSource := []viewSourceTotal{}
	var nets []intel.CurrencyNetWorth
	var accounts []domain.Account // converted
	for _, src := range o.Sources {
		accts, err := s.store.ListAccounts(o.ctx[src.ID], src.ID)
		if err != nil {
			writeViewError(w, err)
			return
		}
		holdings, err := s.store.ListHoldingDetails(o.ctx[src.ID], src.ID, "")
		if err != nil {
			writeViewError(w, err)
			return
		}
		nw := intel.ComputeNetWorth(accts, holdings)
		nets = append(nets, nw...)
		c := fx.ConsolidateNetWorth(nw, o.TargetCurrency, o.rates)
		perSource = append(perSource, viewSourceTotal{src.ID, c.CashBalanceMinor, c.PortfolioMarketMinor, c.TotalNetWorthMinor, len(accts)})
		for _, a := range accts {
			if bal, ok := o.convert(a.BalanceMinor, a.Currency); ok {
				a.BalanceMinor, a.Currency = bal, o.TargetCurrency
				accounts = append(accounts, a)
			}
		}
	}

	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -(months - 1), 0)
	list, err := s.viewTransactions(o, domain.TransactionFilter{FromDate: &from, Unlimited: true})
	if err != nil {
		writeViewError(w, err)
		return
	}
	txs := make([]domain.Transaction, 0, len(list))
	cats := map[string]domain.Category{}
	for _, vt := range list {
		t := vt.Transaction
		amount, ok := o.convert(t.AmountMinor, t.Currency)
		if !ok {
			continue
		}
		t.AmountMinor, t.Currency, t.IsInternalTransfer, t.CategoryID = amount, o.TargetCurrency, vt.Transfer, nil
		if vt.Category != nil {
			t.CategoryID = &vt.Category.Key
			cats[vt.Category.Key] = domain.Category{ID: vt.Category.Key, Name: vt.Category.Name}
		}
		txs = append(txs, t)
	}
	merged := make([]domain.Category, 0, len(cats))
	for _, c := range cats {
		merged = append(merged, c)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"view":               o.CombinedView,
		"net_worth":          fx.ConsolidateNetWorth(nets, o.TargetCurrency, o.rates),
		"by_source":          perSource,
		"monthly":            intel.ComputeMonthlyCashflow(txs),
		"by_category":        intel.ComputeMonthlyCategorySpend(txs, merged),
		"balance_history":    intel.ComputeBalanceHistory(accounts, txs, months, now),
		"transfers":          viewTransferCounts{len(o.match.Matched), len(o.match.Suggestions)},
		"missing_currencies": o.missingCurrencies(),
	})
}

type viewTransferCounts struct {
	Matched   int `json:"matched"`
	Suggested int `json:"suggested"`
}

type viewTransfer struct {
	From   viewTransaction `json:"from"`
	To     viewTransaction `json:"to"`
	Reason string          `json:"reason,omitempty"`
}

// maxListedTransfers caps each list of the transfer review; the newest come first.
const maxListedTransfers = 200

func (s *Server) handleViewTransfers(w http.ResponseWriter, r *http.Request, userID string) {
	o, err := s.openView(r.Context(), userID, r.PathValue("viewId"))
	if err != nil {
		writeViewError(w, err)
		return
	}
	resp := map[string]any{}
	for name, pairs := range map[string][]intel.TransferPair{"matched": o.match.Matched, "suggestions": o.match.Suggestions, "rejected": o.match.Rejected} {
		list := []viewTransfer{}
		for _, p := range pairs[:min(len(pairs), maxListedTransfers)] {
			vt := viewTransfer{Reason: p.Reason}
			for _, side := range []struct {
				of  domain.TransferSide
				out *viewTransaction
			}{{p.Out, &vt.From}, {p.In, &vt.To}} {
				t, err := s.store.GetTransaction(o.ctx[side.of.SourceID], side.of.SourceID, side.of.ID)
				if err != nil {
					writeViewError(w, err)
					return
				}
				*side.out = o.transaction(side.of.SourceID, *t)
			}
			list = append(list, vt)
		}
		resp[name] = list
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleDecideViewTransfer stores the user's answer for a pair. It changes no booking.
func (s *Server) handleDecideViewTransfer(w http.ResponseWriter, r *http.Request, userID string) {
	var req struct {
		FromID   string `json:"from_id"`
		ToID     string `json:"to_id"`
		Decision string `json:"decision"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	o, err := s.openView(r.Context(), userID, r.PathValue("viewId"))
	if err != nil {
		writeViewError(w, err)
		return
	}
	// Both bookings must be visible in this view, whatever the caller knows about ids.
	var from, to *domain.TransferSide
	for _, src := range o.Sources {
		sides, err := s.store.ListTransferSides(o.ctx[src.ID], src.ID)
		if err != nil {
			writeViewError(w, err)
			return
		}
		for i := range sides {
			switch sides[i].ID {
			case req.FromID:
				from = &sides[i]
			case req.ToID:
				to = &sides[i]
			}
		}
	}
	if from == nil || to == nil || !intel.CanBeTransfer(*from, *to) {
		writeError(w, http.StatusBadRequest, "the bookings are no transfer between two sources of this view")
		return
	}
	switch req.Decision {
	case "confirmed", "rejected":
		err = s.store.SetTransferDecision(r.Context(), userID, domain.TransferDecision{OutID: from.ID, InID: to.ID, Confirmed: req.Decision == "confirmed"})
	case "auto":
		err = s.store.ClearTransferDecision(r.Context(), userID, from.ID, to.ID)
	default:
		writeError(w, http.StatusBadRequest, "decision must be confirmed, rejected or auto")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save the decision")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": req.Decision})
}
