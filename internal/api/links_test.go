package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/zLdR89/omerta/internal/demo"
	"github.com/zLdR89/omerta/internal/domain"
)

// TestLinkedAccountsAndDuplicateDecisions walks the demo's linked historical import through
// the API: hidden duplicates are listable, a hidden copy can be kept, and unlinking splits
// the accounts again.
func TestLinkedAccountsAndDuplicateDecisions(t *testing.T) {
	srv, st := newTestAPIServer(t)
	h := srv.Handler()
	ctx := context.Background()
	summary, err := demo.Seed(ctx, st, srv.vault, demo.SeedOptions{DBDSN: ":memory:"})
	if err != nil {
		t.Fatalf("demo.Seed: %v", err)
	}
	loginRec := doCookieReq(h, http.MethodPost, "/api/v1/auth/login", nil, `{"email":"`+demo.DemoEmail+`","password":"`+demo.DemoPassword+`"}`)
	var cookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == "omerta_session" {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatalf("demo login failed: %d", loginRec.Code)
	}
	ws := "/api/v1/workspaces/" + summary.PersonalWorkspaceID

	listAccounts := func() []domain.Account {
		rec := doCookieReq(h, http.MethodGet, ws+"/accounts", cookie, "")
		var out struct {
			Accounts []domain.Account `json:"accounts"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("list accounts: %d %s", rec.Code, rec.Body.String())
		}
		return out.Accounts
	}
	var primary *domain.Account
	accts := listAccounts()
	for i := range accts {
		if len(accts[i].LinkedSources) > 0 {
			primary = &accts[i]
		}
	}
	if primary == nil || primary.LinkedSources[0].HiddenDuplicates != 5 {
		t.Fatalf("expected one primary with 5 hidden duplicates, got %+v", primary)
	}

	hiddenRec := doCookieReq(h, http.MethodGet, ws+"/transactions?duplicates=only&limit=100", cookie, "")
	var hidden struct {
		Transactions []domain.Transaction `json:"transactions"`
		Total        int                  `json:"total"`
	}
	_ = json.Unmarshal(hiddenRec.Body.Bytes(), &hidden)
	if hiddenRec.Code != http.StatusOK || hidden.Total != 5 || hidden.Transactions[0].DuplicateOf == nil {
		t.Fatalf("expected 5 hidden duplicates, got %d (%d)", hidden.Total, hiddenRec.Code)
	}

	keepRec := doCookieReq(h, http.MethodPost, ws+"/transactions/"+hidden.Transactions[0].ID+"/duplicate", cookie, `{"action":"keep"}`)
	var kept domain.Transaction
	_ = json.Unmarshal(keepRec.Body.Bytes(), &kept)
	if keepRec.Code != http.StatusOK || kept.DuplicateOf != nil || kept.DuplicateState != domain.DuplicateKept {
		t.Fatalf("keep decision failed: %d %s", keepRec.Code, keepRec.Body.String())
	}
	if bad := doCookieReq(h, http.MethodPost, ws+"/transactions/"+kept.ID+"/duplicate", cookie, `{"action":"maybe"}`); bad.Code != http.StatusBadRequest {
		t.Fatalf("unknown action must be rejected, got %d", bad.Code)
	}

	unlinkRec := doCookieReq(h, http.MethodPost, ws+"/accounts/"+primary.ID+"/unlink", cookie, "")
	if unlinkRec.Code != http.StatusOK {
		t.Fatalf("unlink: %d %s", unlinkRec.Code, unlinkRec.Body.String())
	}
	if after := listAccounts(); len(after) != len(accts)+1 {
		t.Fatalf("unlinking must list the source on its own again: %d -> %d", len(accts), len(after))
	}
	if rec := doCookieReq(h, http.MethodGet, ws+"/transactions?duplicates=only", cookie, ""); rec.Code != http.StatusOK {
		t.Fatalf("list duplicates after unlink: %d", rec.Code)
	} else {
		var out struct {
			Total int `json:"total"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if out.Total != 0 {
			t.Fatalf("split accounts keep no duplicate marks, got %d", out.Total)
		}
	}
}
