package connector

import (
	"bytes"
	"io"
	"net/http"
	"testing"

	"github.com/zLdR89/omerta/internal/domain"
)

type pngTransport struct{ hits []string }

func (p *pngTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	p.hits = append(p.hits, r.URL.String())
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"image/png"}},
		Body: io.NopCloser(bytes.NewReader([]byte("\x89PNG fake"))), Request: r}, nil
}

// Banks that only appear through imports get their logo from a live connection's bank list.
func TestImportOnlyBanksGetLogosFromTheBankList(t *testing.T) {
	e := newDupEnv(t)
	tr := &pngTransport{}
	old := logoHTTPClient
	logoHTTPClient = &http.Client{Transport: tr}
	t.Cleanup(func() { logoHTTPClient = old })

	imported := &domain.Account{WorkspaceID: e.ws, ConnectionID: e.imp.ID, ExternalID: "imp:x",
		Name: "Verrechnungskonto", BankName: "Trade Republic", AccountType: "checking", Currency: "EUR"}
	if err := e.st.UpsertAccount(e.ctx, imported); err != nil {
		t.Fatal(err)
	}
	e.svc.storeKnownBankLogos(e.ctx, map[string]string{
		"Trade Republic Bank": "https://cdn.enablebanking.com/trade-republic.png",
		"Unused Bank":         "https://cdn.enablebanking.com/unused.png",
	})
	if len(tr.hits) != 1 {
		t.Fatalf("expected exactly the Trade Republic logo to be fetched, got %v", tr.hits)
	}
	accts, _ := e.st.ListAccountsWithLinked(e.ctx, e.ws)
	if len(accts) != 1 || accts[0].BankLogo == "" {
		t.Fatalf("imported account has no logo: %+v", accts)
	}
	// Stored logos are not fetched again.
	e.svc.storeKnownBankLogos(e.ctx, map[string]string{"Trade Republic Bank": "https://cdn.enablebanking.com/trade-republic.png"})
	if len(tr.hits) != 1 {
		t.Fatalf("logo fetched twice: %v", tr.hits)
	}
}
