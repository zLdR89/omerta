package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/mail"
)

const (
	resetMailLimit  = 3
	resetMailWindow = time.Hour
)

// SetMailer turns on mails. publicURL is the address people reach this server at. Links are
// built from it and never from the request's Host header, which an attacker could choose.
func (s *Server) SetMailer(m mail.Sender, publicURL string) {
	s.mailer = m
	s.publicURL = strings.TrimRight(publicURL, "/")
}

func (s *Server) mailAvailable() bool { return s.mailer != nil && s.publicURL != "" }

// notifyUser sends a security notice in the background; a failure is only logged.
func (s *Server) notifyUser(r *http.Request, userID, kind, detail string) {
	if !s.mailAvailable() {
		return
	}
	lang := mail.Lang(r.Header.Get("Accept-Language"))
	s.inBackground(r, func(ctx context.Context) {
		u, err := s.store.GetUserByID(ctx, userID)
		if err != nil {
			return
		}
		subject, body := mail.Notice(lang, kind, detail)
		if err := s.mailer.Send(ctx, u.Email, subject, body); err != nil {
			s.logger.Warn("security notice not sent", "kind", kind, "error", err)
		}
	})
}

func (s *Server) inBackground(r *http.Request, fn func(ctx context.Context)) {
	ctx := context.WithoutCancel(r.Context())
	go func() {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		fn(ctx)
	}()
}

// sendInvite mails an invite link; the invite exists either way.
func (s *Server) sendInvite(r *http.Request, p *auth.Principal, to, path string) bool {
	subject, body := mail.Invite(mail.Lang(r.Header.Get("Accept-Language")), s.userName(r.Context(), p.UserID), s.publicURL+path)
	if err := s.mailer.Send(r.Context(), to, subject, body); err != nil {
		s.logger.Warn("invite mail not sent", "error", err)
		return false
	}
	return true
}

// handleRequestPasswordReset mails a reset link. The answer is the same whether or not the
// address belongs to a user, and all work happens after it, so timing tells nothing either.
func (s *Server) handleRequestPasswordReset(w http.ResponseWriter, r *http.Request) {
	if !s.mailAvailable() {
		writeError(w, http.StatusServiceUnavailable, "this server cannot send mail; ask its admin for a reset link")
		return
	}
	var req struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if ok, _ := s.resetLimiter.Allow(auth.HashToken(email), time.Now().UTC()); ok {
		lang := mail.Lang(r.Header.Get("Accept-Language"))
		s.inBackground(r, func(ctx context.Context) { s.mailPasswordReset(ctx, email, lang) })
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}

func (s *Server) mailPasswordReset(ctx context.Context, email, lang string) {
	u, err := s.store.GetUserByEmail(ctx, email)
	if err != nil || u.DisabledAt != nil {
		return
	}
	offer, err := s.authSvc.CreateInvite(ctx, &domain.Invite{Kind: domain.InvitePasswordReset, UserID: &u.ID, CreatedBy: u.ID})
	if err != nil {
		s.logger.Error("password reset not created", "error", err)
		return
	}
	subject, body := mail.PasswordReset(lang, s.publicURL+resetPath(offer.Secret))
	if err := s.mailer.Send(ctx, u.Email, subject, body); err != nil {
		s.logger.Warn("password reset mail not sent", "error", err)
	}
}

func (s *Server) handleTestMail(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.mailAvailable() {
		writeError(w, http.StatusServiceUnavailable, "mail is not configured on this server")
		return
	}
	subject, body := mail.Test(mail.Lang(r.Header.Get("Accept-Language")))
	if err := s.mailer.Send(r.Context(), p.Email, subject, body); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "sent"})
}

func resetPath(secret string) string { return "/reset#" + secret }
