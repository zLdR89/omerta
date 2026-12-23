package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

type sentMail struct{ to, subject, body string }

type fakeMailer struct {
	sent chan sentMail
	fail bool
}

func (f *fakeMailer) Send(_ context.Context, to, subject, body string) error {
	if f.fail {
		return errors.New("mail server is down")
	}
	f.sent <- sentMail{to, subject, body}
	return nil
}

func (f *fakeMailer) next(t *testing.T) sentMail {
	t.Helper()
	select {
	case m := <-f.sent:
		return m
	case <-time.After(5 * time.Second):
		t.Fatal("no mail sent")
		return sentMail{}
	}
}

func (f *fakeMailer) none(t *testing.T) {
	t.Helper()
	select {
	case m := <-f.sent:
		t.Fatalf("unexpected mail: %+v", m)
	case <-time.After(150 * time.Millisecond):
	}
}

func newMailEnv(t *testing.T) (*membersEnv, *fakeMailer) {
	t.Helper()
	e, srv := newMembersEnvServer(t)
	f := &fakeMailer{sent: make(chan sentMail, 10)}
	srv.SetMailer(f, "https://omerta.example.test/")
	return e, f
}

func TestWithoutMailServer(t *testing.T) {
	e := newMembersEnv(t)
	if st := e.want(http.StatusOK, "GET", "/auth/status", nil, nil); st["mail_available"] != false {
		t.Fatalf("status = %v", st)
	}
	e.want(http.StatusServiceUnavailable, "POST", "/auth/password-reset", obj{"email": "owner@example.test"}, nil)
	e.want(http.StatusServiceUnavailable, "POST", "/admin/mail/test", nil, e.owner)
	e.want(http.StatusBadRequest, "POST", "/workspaces/"+e.ws+"/invites", obj{"kind": "workspace", "role": "viewer", "email": "sam@example.test"}, e.owner)
}

func TestInviteAndResetMails(t *testing.T) {
	e, f := newMailEnv(t)
	inv := e.want(http.StatusCreated, "POST", "/workspaces/"+e.ws+"/invites", obj{"kind": "workspace", "role": "viewer", "email": "sam@example.test"}, e.owner)
	m := f.next(t)
	if inv["mail_sent"] != true || m.to != "sam@example.test" || !strings.Contains(m.body, "https://omerta.example.test/invite#"+inv["secret"].(string)) {
		t.Fatalf("invite mail = %+v, response %v", m, inv)
	}
	if strings.Contains(m.subject+m.body, "Home") || strings.Contains(m.subject+m.body, "owner@") {
		t.Fatalf("the mail names neither workspace nor email: %+v", m)
	}
	e.want(http.StatusBadRequest, "POST", "/admin/invites", obj{"email": "no address"}, e.owner)
	e.want(http.StatusCreated, "POST", "/admin/invites", nil, e.owner)
	f.none(t)

	// Known and unknown addresses get the same answer; only the known one a mail.
	known := e.want(http.StatusAccepted, "POST", "/auth/password-reset", obj{"email": "Owner@example.test"}, nil)
	m = f.next(t)
	unknown := e.want(http.StatusAccepted, "POST", "/auth/password-reset", obj{"email": "nobody@example.test"}, nil)
	f.none(t)
	if known["status"] != unknown["status"] {
		t.Fatalf("answers differ: %v %v", known, unknown)
	}
	_, rest, ok := strings.Cut(m.body, "https://omerta.example.test/reset#")
	if !ok {
		t.Fatalf("reset mail = %+v", m)
	}
	e.want(http.StatusOK, "POST", "/auth/password-reset/redeem", obj{"secret": strings.Fields(rest)[0], "new_password": "another-test-password-456"}, nil)
	if m := f.next(t); m.to != "owner@example.test" { // password changed notice
		t.Fatalf("notice = %+v", m)
	}
	// An address cannot be flooded.
	for range resetMailLimit {
		e.want(http.StatusAccepted, "POST", "/auth/password-reset", obj{"email": "owner@example.test"}, nil)
	}
	for range resetMailLimit - 1 {
		f.next(t)
	}
	f.none(t)
}

func TestFailedMailNeverBlocks(t *testing.T) {
	e, f := newMailEnv(t)
	f.fail = true
	inv := e.want(http.StatusCreated, "POST", "/workspaces/"+e.ws+"/invites", obj{"kind": "workspace", "role": "viewer", "email": "sam@example.test"}, e.owner)
	if inv["mail_sent"] != false || inv["secret"] == "" {
		t.Fatalf("response = %v", inv)
	}
	e.want(http.StatusOK, "POST", "/auth/me/password", obj{"current_password": testPassword, "new_password": "another-test-password-456"}, e.owner)
	e.want(http.StatusBadGateway, "POST", "/admin/mail/test", nil, e.owner)
}

func TestSecurityNotices(t *testing.T) {
	e, f := newMailEnv(t)
	e.want(http.StatusCreated, "POST", "/invites/pair", obj{"secret": e.invite("viewer"), "email": "sam@example.test", "password": testPassword, "register": true, "name": "Sam's phone"}, nil)
	if m := f.next(t); m.to != "sam@example.test" || !strings.Contains(m.body, "Sam's phone") {
		t.Fatalf("device notice = %+v", m)
	}
	for _, m := range e.want(http.StatusOK, "GET", "/workspaces/"+e.ws+"/members", nil, e.owner)["members"].([]any) {
		if m := m.(obj); m["role"] == "viewer" {
			e.want(http.StatusNoContent, "DELETE", "/workspaces/"+e.ws+"/members/"+m["user_id"].(string), nil, e.owner)
		}
	}
	if m := f.next(t); m.to != "sam@example.test" || !strings.Contains(m.body, "Home") {
		t.Fatalf("removal notice = %+v", m)
	}
	e.want(http.StatusOK, "POST", "/admin/mail/test", nil, e.owner)
	if m := f.next(t); m.to != "owner@example.test" {
		t.Fatalf("test mail = %+v", m)
	}
}
