package store

import (
	"context"
	"testing"

	"github.com/zLdR89/omerta/internal/domain"
)

// runAccountLabelParitySuite checks the account label backfill on SQLite and PostgreSQL.
func runAccountLabelParitySuite(t *testing.T, st *Store, workspaceID string) {
	t.Helper()
	ctx := context.Background()
	conn := &domain.Connection{WorkspaceID: workspaceID, Provider: "manual_import", Name: "Label import", Status: "active"}
	if err := st.CreateConnection(ctx, conn); err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}
	labels := map[string]string{
		"lbl-iban":  "DE89370400440532013000",
		"lbl-card":  "4111111111111111",
		"lbl-plain": "Household pocket",
	}
	ids := map[string]string{}
	for ext, name := range labels {
		a := &domain.Account{WorkspaceID: workspaceID, ConnectionID: conn.ID, ExternalID: ext, Name: name}
		if err := st.UpsertAccount(ctx, a); err != nil {
			t.Fatalf("UpsertAccount %s: %v", ext, err)
		}
		ids[ext] = a.ID
	}
	hash := func(iban string) string { return "hash:" + iban }
	n, err := st.BackfillAccountLabels(ctx, hash)
	if err != nil || n != 2 {
		t.Fatalf("BackfillAccountLabels: n=%d err=%v", n, err)
	}
	if n, err := st.BackfillAccountLabels(ctx, hash); err != nil || n != 0 {
		t.Fatalf("second backfill must be a no-op: n=%d err=%v", n, err)
	}
	accts, err := st.ListAccounts(ctx, workspaceID)
	if err != nil {
		t.Fatalf("ListAccounts: %v", err)
	}
	byID := map[string]domain.Account{}
	for _, a := range accts {
		byID[a.ID] = a
	}
	if a := byID[ids["lbl-iban"]]; a.IBANHash != "hash:DE89370400440532013000" || a.Name != "DE89 **** **** **** 3000" || a.IBANMasked != a.Name {
		t.Fatalf("iban label not repaired: %+v", a)
	}
	if a := byID[ids["lbl-card"]]; a.Name != "Card **** 1111" || a.IBANHash != "" {
		t.Fatalf("card label not masked: %+v", a)
	}
	if a := byID[ids["lbl-plain"]]; a.Name != "Household pocket" {
		t.Fatalf("plain label changed: %+v", a)
	}
}

// runAccountPresentationParitySuite checks nickname, hidden, manual order, bank backfill
// and that a sync never overwrites the user's nickname (SQLite and PostgreSQL).
func runAccountPresentationParitySuite(t *testing.T, st *Store, workspaceID string) {
	t.Helper()
	ctx := context.Background()
	live := &domain.Connection{WorkspaceID: workspaceID, Provider: "enable_banking", Name: "Example Bank", Status: "active"}
	imp := &domain.Connection{WorkspaceID: workspaceID, Provider: "manual_import", Name: "File import", Status: "active"}
	for _, c := range []*domain.Connection{live, imp} {
		if err := st.CreateConnection(ctx, c); err != nil {
			t.Fatalf("CreateConnection: %v", err)
		}
	}
	a := &domain.Account{WorkspaceID: workspaceID, ConnectionID: live.ID, ExternalID: "pres-a", Name: "Holder Name", Product: "Giro"}
	b := &domain.Account{WorkspaceID: workspaceID, ConnectionID: imp.ID, ExternalID: "pres-b", Name: "someone@example.org"}
	a.IBANHash = "pres-shared-hash"
	c := &domain.Account{WorkspaceID: workspaceID, ConnectionID: imp.ID, ExternalID: "pres-c", Name: "Imported", IBANHash: "pres-shared-hash"}
	for _, x := range []*domain.Account{a, b, c} {
		if err := st.UpsertAccount(ctx, x); err != nil {
			t.Fatalf("UpsertAccount: %v", err)
		}
	}
	if _, err := st.BackfillBankNames(ctx); err != nil {
		t.Fatalf("BackfillBankNames: %v", err)
	}
	nick, hidden, group := "Household", true, "  Holiday  "
	if err := st.UpdateAccountMetadata(ctx, workspaceID, a.ID, AccountPatch{Nickname: &nick, Hidden: &hidden, GroupName: &group}); err != nil {
		t.Fatalf("UpdateAccountMetadata: %v", err)
	}
	// A later sync updates provider fields but keeps the nickname and the hidden flag.
	resync := &domain.Account{WorkspaceID: workspaceID, ConnectionID: live.ID, ExternalID: "pres-a", Name: "Holder Name", Product: "Giro Plus"}
	if err := st.UpsertAccount(ctx, resync); err != nil {
		t.Fatalf("resync: %v", err)
	}
	if err := st.ReorderAccounts(ctx, workspaceID, []string{b.ID, a.ID, c.ID}); err != nil {
		t.Fatalf("ReorderAccounts: %v", err)
	}
	if err := st.ReorderAccounts(ctx, workspaceID, []string{"missing"}); err == nil {
		t.Fatal("reordering an unknown account must fail")
	}
	got, err := st.GetAccount(ctx, workspaceID, a.ID)
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	if got.Nickname != "Household" || !got.Hidden || got.Product != "Giro Plus" || got.BankName != "Example Bank" || got.SortOrder != 1 ||
		got.GroupName != "Holiday" {
		t.Fatalf("account a: %+v", got)
	}
	if gotC, _ := st.GetAccount(ctx, workspaceID, c.ID); gotC.BankName != "Example Bank" {
		t.Fatalf("import with a live sibling IBAN should inherit its bank: %+v", gotC)
	}
	gotB, _ := st.GetAccount(ctx, workspaceID, b.ID)
	if gotB.BankName != "PayPal" || gotB.SortOrder != 0 {
		t.Fatalf("account b: %+v", gotB)
	}

	// Types: derived ones are refined, one set by hand survives both backfill and sync.
	pocket := &domain.Account{WorkspaceID: workspaceID, ConnectionID: live.ID, ExternalID: "pres-pocket", Name: "Holder Name", BankName: "Example Bank", Product: "Example Pocket", IBANHash: "pres-pocket-hash"}
	card := &domain.Account{WorkspaceID: workspaceID, ConnectionID: live.ID, ExternalID: "pres-card", Name: "Holder Name", BankName: "Example Bank", Product: "PayPal Visa", AccountType: "card"}
	for _, x := range []*domain.Account{pocket, card} {
		if err := st.UpsertAccount(ctx, x); err != nil {
			t.Fatalf("UpsertAccount: %v", err)
		}
	}
	typeOf := func(id string) string {
		t.Helper()
		x, err := st.GetAccount(ctx, workspaceID, id)
		if err != nil {
			t.Fatalf("GetAccount: %v", err)
		}
		return x.AccountType
	}
	if _, err := st.BackfillAccountTypes(ctx); err != nil {
		t.Fatalf("BackfillAccountTypes: %v", err)
	}
	if typeOf(pocket.ID) != "savings" || typeOf(b.ID) != "wallet" || typeOf(a.ID) != "checking" || typeOf(card.ID) != "card" {
		t.Fatalf("types: pocket=%s paypal=%s giro=%s card=%s", typeOf(pocket.ID), typeOf(b.ID), typeOf(a.ID), typeOf(card.ID))
	}
	checking := "checking"
	if err := st.UpdateAccountMetadata(ctx, workspaceID, pocket.ID, AccountPatch{AccountType: &checking}); err != nil {
		t.Fatalf("set type: %v", err)
	}
	// An unrelated edit must not drop the lock.
	if err := st.UpdateAccountMetadata(ctx, workspaceID, pocket.ID, AccountPatch{Nickname: &nick}); err != nil {
		t.Fatalf("set nickname: %v", err)
	}
	pocket.AccountType = "savings"
	if err := st.UpsertAccount(ctx, pocket); err != nil {
		t.Fatalf("resync pocket: %v", err)
	}
	if n, err := st.BackfillAccountTypes(ctx); err != nil || n != 0 || typeOf(pocket.ID) != "checking" {
		t.Fatalf("hand-set type must stay: n=%d err=%v type=%s", n, err, typeOf(pocket.ID))
	}
	listed, err := st.ListAccounts(ctx, workspaceID)
	if err != nil {
		t.Fatalf("ListAccounts: %v", err)
	}
	for _, x := range listed {
		if x.ID == card.ID && (x.Brand != "PayPal" || x.BankLogo != "/api/v1/merchant-logos/paypal.svg") {
			t.Fatalf("co-branded card: brand=%q logo=%q", x.Brand, x.BankLogo)
		}
	}

	// Non-IBAN identity backfill (PayPal e-mail + masked card_last4) + ADR-0010 AutoLinkAccounts.
	hashID := func(kind, val string) string { return kind + ":" + val }
	backfilled, err := st.BackfillAccountIdentities(ctx, hashID)
	if err != nil || backfilled != 2 {
		t.Fatalf("BackfillAccountIdentities: n=%d err=%v (want 2: PayPal e-mail + masked card_last4)", backfilled, err)
	}
	if backfilled2, err := st.BackfillAccountIdentities(ctx, hashID); err != nil || backfilled2 != 0 {
		t.Fatalf("second BackfillAccountIdentities must be no-op: n=%d err=%v", backfilled2, err)
	}

	ppConn := &domain.Connection{WorkspaceID: workspaceID, Provider: "enable_banking", Name: "PayPal", Status: "active"}
	if err := st.CreateConnection(ctx, ppConn); err != nil {
		t.Fatalf("CreateConnection PayPal: %v", err)
	}
	ppLive := &domain.Account{
		WorkspaceID:  workspaceID,
		ConnectionID: ppConn.ID,
		ExternalID:   "eb-pp-uid-1",
		Name:         "someone@example.org",
		IdentityHash: hashID("email", "someone@example.org"),
		AccountType:  "cash",
		Currency:     "EUR",
	}
	if err := st.UpsertAccount(ctx, ppLive); err != nil {
		t.Fatalf("UpsertAccount ppLive: %v", err)
	}

	// Consent renewal rotates UID -> AdoptAccountByIdentity updates ppLive in place.
	if err := st.AdoptAccountByIdentity(ctx, ppConn.ID, "eb-pp-uid-2", ppLive.IdentityHash, "EUR", map[string]bool{"eb-pp-uid-2": true}); err != nil {
		t.Fatalf("AdoptAccountByIdentity: %v", err)
	}
	ppRenewed := &domain.Account{
		WorkspaceID:  workspaceID,
		ConnectionID: ppConn.ID,
		ExternalID:   "eb-pp-uid-2",
		Name:         "someone@example.org",
		IdentityHash: ppLive.IdentityHash,
		AccountType:  "cash",
		Currency:     "EUR",
		BalanceMinor: 4200,
	}
	if err := st.UpsertAccount(ctx, ppRenewed); err != nil {
		t.Fatalf("UpsertAccount ppRenewed: %v", err)
	}
	if ppRenewed.ID != ppLive.ID {
		t.Fatalf("expected AdoptAccountByIdentity to reuse %s, got %s", ppLive.ID, ppRenewed.ID)
	}

	// ADR-0010 AutoLinkAccounts must link import account b into live account ppLive automatically.
	if err := st.AutoLinkAccounts(ctx, workspaceID); err != nil {
		t.Fatalf("AutoLinkAccounts: %v", err)
	}
	reloadedB, err := st.GetAccount(ctx, workspaceID, b.ID)
	if err != nil {
		t.Fatalf("GetAccount b: %v", err)
	}
	if reloadedB.LinkedAccountID == nil || *reloadedB.LinkedAccountID != ppLive.ID {
		t.Fatalf("expected PayPal import %s to auto-link into %s, got %+v", b.ID, ppLive.ID, reloadedB.LinkedAccountID)
	}

	// Fallback merge suggestion when neither PayPal USD account has an identity_hash.
	ppUSDImp := &domain.Account{
		WorkspaceID:  workspaceID,
		ConnectionID: imp.ID,
		ExternalID:   "fg:paypal-usd",
		Name:         "PayPal USD Import",
		Currency:     "USD",
	}
	ppUSDLive := &domain.Account{
		WorkspaceID:  workspaceID,
		ConnectionID: ppConn.ID,
		ExternalID:   "eb-pp-usd",
		Name:         "PayPal USD",
		Currency:     "USD",
	}
	for _, x := range []*domain.Account{ppUSDImp, ppUSDLive} {
		if err := st.UpsertAccount(ctx, x); err != nil {
			t.Fatalf("UpsertAccount USD PayPal: %v", err)
		}
	}
	suggestions, err := st.ListAccountMergeSuggestions(ctx, workspaceID)
	if err != nil {
		t.Fatalf("ListAccountMergeSuggestions: %v", err)
	}
	foundFallback := false
	for _, s := range suggestions {
		if s.SourceAccount.ID == ppUSDImp.ID && s.TargetAccount.ID == ppUSDLive.ID && s.MatchReason == "paypal_provider" {
			foundFallback = true
		}
	}
	if !foundFallback {
		t.Fatalf("expected paypal_provider fallback suggestion, got %+v", suggestions)
	}
}
