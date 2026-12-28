package api

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/mail"
)

const (
	oidcCookie = "omerta_oidc"
	oidcPath   = "/api/v1/auth/oidc"
)

// OIDCCallbackPath is what the operator registers at the provider, after the public address.
const OIDCCallbackPath = oidcPath + "/callback"

// SetOIDC turns on sign-in with an identity provider. name labels the button; publicURL is the
// address the provider sends people back to.
func (s *Server) SetOIDC(o *auth.OIDC, name, publicURL string) {
	s.oidc, s.oidcName, s.oidcURL = o, name, publicURL
}

// oidcInfo is the public part of the settings, or nil.
func (s *Server) oidcInfo() map[string]any {
	if s.oidc == nil {
		return nil
	}
	return map[string]any{"name": s.oidcName, "login_url": s.oidcURL + oidcPath + "/login"}
}

func (s *Server) setOIDCCookie(w http.ResponseWriter, value string, maxAge int) {
	// #nosec G124 -- Secure follows the public address; HttpOnly and SameSite=Lax are always set.
	http.SetCookie(w, &http.Cookie{
		Name: oidcCookie, Value: value, Path: oidcPath, MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: strings.HasPrefix(s.oidcURL, "https://"),
	})
}

func (s *Server) handleOIDCLogin(w http.ResponseWriter, r *http.Request) {
	if s.oidc == nil {
		writeError(w, http.StatusNotFound, "single sign-on is not set up")
		return
	}
	address, sealed, err := s.oidc.Start(r.Context(), "")
	if err != nil {
		s.logger.Error("single sign-on failed", "error", err)
		s.oidcDone(w, r, false, "error=unavailable")
		return
	}
	s.setOIDCCookie(w, sealed, 600)
	http.Redirect(w, r, address, http.StatusFound)
}

// oidcDone returns to the web UI, which explains the result: on the sign-in page, or in the
// account settings for someone who is signed in.
func (s *Server) oidcDone(w http.ResponseWriter, r *http.Request, signedIn bool, result string) {
	target := s.oidcURL + "/"
	if signedIn {
		target += "settings/account"
	}
	if result != "" {
		target += "?sso_" + result
	}
	http.Redirect(w, r, target, http.StatusFound)
}

func (s *Server) handleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	if s.oidc == nil {
		writeError(w, http.StatusNotFound, "single sign-on is not set up")
		return
	}
	sealed := ""
	if c, err := r.Cookie(oidcCookie); err == nil {
		sealed = c.Value
	}
	s.setOIDCCookie(w, "", -1)
	sessionUser := ""
	if c, err := r.Cookie(auth.SessionCookieName); err == nil {
		if p, err := s.authSvc.AuthenticateSession(r.Context(), c.Value); err == nil {
			sessionUser = p.UserID
		}
	}
	q := r.URL.Query()
	if q.Get("error") != "" { // e.g. access_denied; the text comes from outside and is not shown
		s.oidcDone(w, r, sessionUser != "", "error=denied")
		return
	}
	u, linked, err := s.oidc.Finish(r.Context(), sealed, q.Get("state"), q.Get("code"), sessionUser)
	if err != nil {
		reason := "failed"
		switch {
		case errors.Is(err, auth.ErrOIDCFlow):
			reason = "expired"
		case errors.Is(err, auth.ErrOIDCNotConnected):
			reason = "not_connected"
		case errors.Is(err, auth.ErrOIDCTaken):
			reason = "taken"
		case errors.Is(err, auth.ErrUserDisabled):
			reason = "disabled"
		case errors.Is(err, auth.ErrInvalidInput):
			reason = "no_email"
		default:
			s.logger.Error("single sign-on failed", "error", err)
		}
		s.oidcDone(w, r, sessionUser != "", "error="+reason)
		return
	}
	p := &auth.Principal{Kind: "session", UserID: u.ID}
	if linked {
		s.audit(r.Context(), p, "user.sso_connected", "", s.oidcName)
		s.notifyUser(r, u.ID, mail.NoticeSSOConnected, s.oidcName)
		s.oidcDone(w, r, true, "connected=1")
		return
	}
	cookie, err := s.authSvc.StartSession(r.Context(), u.ID)
	if err != nil {
		s.logger.Error("single sign-on failed", "error", err)
		s.oidcDone(w, r, sessionUser != "", "error=failed")
		return
	}
	http.SetCookie(w, cookie)
	s.oidcDone(w, r, false, "")
}

// handleOIDCStatus tells the signed-in user whether their sign-in is connected.
func (s *Server) handleOIDCStatus(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userAny) {
		return
	}
	if s.oidc == nil {
		writeJSON(w, http.StatusOK, map[string]any{"available": false, "name": "", "connected": false, "has_password": true})
		return
	}
	connected, hasPassword, err := s.oidc.Status(r.Context(), p.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read the connection")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"available": true, "name": s.oidcName, "connected": connected, "has_password": hasPassword,
	})
}

// handleOIDCConnect starts connecting the signed-in user. It adds a way to sign in, so it asks
// for the password, like changing the password does.
func (s *Server) handleOIDCConnect(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userCritical) {
		return
	}
	if p.Kind != "session" {
		writeError(w, http.StatusForbidden, "connect the sign-in in the browser")
		return
	}
	if s.oidc == nil {
		writeError(w, http.StatusNotFound, "single sign-on is not set up")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// The provider answers at the public address; cookies of another address would be missing there.
	if u, err := url.Parse(s.oidcURL); err != nil || !strings.EqualFold(u.Host, r.Host) {
		writeError(w, http.StatusConflict, "open Omerta at "+s.oidcURL+" to connect the sign-in")
		return
	}
	if err := s.authSvc.ConfirmPassword(r.Context(), p.Email, req.Password); err != nil {
		if errors.Is(err, auth.ErrInvalidCreds) {
			writeError(w, http.StatusForbidden, "current password is wrong")
			return
		}
		s.writeAuthError(w, err, "failed to connect the sign-in")
		return
	}
	address, sealed, err := s.oidc.Start(r.Context(), p.UserID)
	if err != nil {
		s.logger.Error("single sign-on failed", "error", err)
		writeError(w, http.StatusBadGateway, "the identity provider does not answer")
		return
	}
	s.setOIDCCookie(w, sealed, 600)
	writeJSON(w, http.StatusOK, map[string]string{"url": address})
}

func (s *Server) handleOIDCDisconnect(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userCritical) {
		return
	}
	if s.oidc == nil {
		writeError(w, http.StatusNotFound, "single sign-on is not set up")
		return
	}
	if err := s.oidc.Disconnect(r.Context(), p.UserID); err != nil {
		if errors.Is(err, auth.ErrOIDCOnlySignIn) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to disconnect")
		return
	}
	s.audit(r.Context(), p, "user.sso_disconnected", "", s.oidcName)
	writeJSON(w, http.StatusOK, map[string]string{"status": "disconnected"})
}
