package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/mail"
	"github.com/zLdR89/omerta/internal/store"
)

// Members, invites, account shares, passwords and user administration (Plan 17, ADR-0012).

const demoDisabledMsg = "not available in the demo"

// refuseInDemo blocks actions that would lock other visitors out of the shared demo or
// create users in it. It writes the response itself.
func (s *Server) refuseInDemo(w http.ResponseWriter) bool {
	if s.sysInfo.DemoMode {
		writeError(w, http.StatusForbidden, demoDisabledMsg)
	}
	return s.sysInfo.DemoMode
}

// writeAuthError maps registration, sign-in and invite errors to a response.
func (s *Server) writeAuthError(w http.ResponseWriter, err error, fallback string) {
	var wait *auth.TooManyAttemptsError
	switch {
	case errors.As(err, &wait):
		w.Header().Set("Retry-After", strconv.Itoa(wait.Seconds()))
		writeError(w, http.StatusTooManyRequests, err.Error())
	case errors.Is(err, auth.ErrInvalidCreds):
		writeError(w, http.StatusUnauthorized, "invalid credentials")
	case errors.Is(err, auth.ErrUserDisabled), errors.Is(err, auth.ErrRegistrationDisabled):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, auth.ErrEmailExists), errors.Is(err, store.ErrAlreadyMember), errors.Is(err, store.ErrInviteNewAccount):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, store.ErrInviteInvalid):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, auth.ErrInvalidInput), errors.Is(err, auth.ErrInvalidPublicKey):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.logger.Error(fallback, "error", err)
		writeError(w, http.StatusInternalServerError, fallback)
	}
}

// requireAdmin lets only the instance admin through.
func (s *Server) requireAdmin(need userAction, next func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.PrincipalFromContext(r.Context())
		if p == nil || !p.IsUser() || p.UserRole != "admin" {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		if s.allowUserPrincipal(w, r, p, need) {
			next(w, r, p)
		}
	})
}

// userName is how other people see a user; "" when the user is gone.
func (s *Server) userName(ctx context.Context, userID string) string {
	u, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		return ""
	}
	return u.Name()
}

// ---------------- Members ----------------

func (s *Server) handleListMembers(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	wsID := r.PathValue("workspaceId")
	list, err := s.store.ListMembers(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list members")
		return
	}
	owner := s.authSvc.AuthorizeWorkspace(r.Context(), p, wsID, auth.ScopeAdmin) == nil
	for i := range list {
		if !owner && list[i].UserID != p.UserID {
			list[i].Email = ""
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": list})
}

func (s *Server) handleUpdateMember(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userCritical) {
		return
	}
	wsID, userID := r.PathValue("workspaceId"), r.PathValue("userId")
	var req struct {
		Role     *string `json:"role"`
		PersonID *string `json:"person_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Role != nil && !domain.ValidRole(*req.Role) {
		writeError(w, http.StatusBadRequest, "role must be owner, editor or viewer")
		return
	}
	if req.PersonID != nil && *req.PersonID != "" {
		if _, err := s.store.GetPerson(r.Context(), wsID, *req.PersonID); err != nil {
			writeError(w, http.StatusBadRequest, "person_id does not belong to workspace")
			return
		}
	}
	if err := s.store.UpdateMember(r.Context(), wsID, userID, store.MemberPatch{Role: req.Role, PersonID: req.PersonID}); err != nil {
		writeMemberError(w, err)
		return
	}
	name := s.userName(r.Context(), userID)
	if req.Role != nil {
		s.audit(r.Context(), p, "member.role_changed", wsID, name+": "+*req.Role)
	}
	if req.PersonID != nil {
		s.audit(r.Context(), p, "member.person_changed", wsID, name)
	}
	s.handleListMembers(w, r)
}

func writeMemberError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "member not found")
	case errors.Is(err, store.ErrLastOwner), errors.Is(err, store.ErrPersonTaken):
		writeError(w, http.StatusConflict, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "failed to change member")
	}
}

func (s *Server) handleRemoveMember(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userCritical) {
		return
	}
	s.removeMember(w, r, p, r.PathValue("userId"), "member.removed")
}

// handleLeaveWorkspace ends the caller's own membership, whatever their role.
func (s *Server) handleLeaveWorkspace(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userCritical) {
		return
	}
	s.removeMember(w, r, p, p.UserID, "member.left")
}

func (s *Server) removeMember(w http.ResponseWriter, r *http.Request, p *auth.Principal, userID, action string) {
	wsID := r.PathValue("workspaceId")
	if userID == "me" {
		userID = p.UserID
	}
	name := s.userName(r.Context(), userID)
	if err := s.store.RemoveMember(r.Context(), wsID, userID); err != nil {
		writeMemberError(w, err)
		return
	}
	s.audit(r.Context(), p, action, wsID, name)
	if userID != p.UserID {
		if ws, err := s.store.GetWorkspace(r.Context(), wsID); err == nil {
			s.notifyUser(r, userID, mail.NoticeRemoved, ws.Name)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListWorkspaceAudit(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	events, err := s.store.ListWorkspaceAuditEvents(r.Context(), r.PathValue("workspaceId"), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list audit events")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}

// ---------------- Account shares ----------------

func (s *Server) handleListShares(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListShares(r.Context(), r.PathValue("workspaceId"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list shares")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shares": list})
}

func (s *Server) handleUpdateShare(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userCritical) {
		return
	}
	wsID, userID := r.PathValue("workspaceId"), r.PathValue("shareId")
	var req struct {
		Access     string   `json:"access"`
		AccountIDs []string `json:"account_ids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Access != "" && req.Access != domain.AccessView && req.Access != domain.AccessEdit {
		writeError(w, http.StatusBadRequest, "access must be view or edit")
		return
	}
	if req.AccountIDs != nil && len(req.AccountIDs) == 0 {
		writeError(w, http.StatusBadRequest, "account_ids must list at least one account; delete the share to end it")
		return
	}
	if err := s.store.UpdateShare(r.Context(), wsID, userID, req.Access, req.AccountIDs, p.UserID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "share or account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to change share")
		return
	}
	s.audit(r.Context(), p, "share.changed", wsID, s.userName(r.Context(), userID))
	s.handleListShares(w, r)
}

func (s *Server) handleDeleteShare(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userAdmin) {
		return
	}
	s.endShare(w, r, p, r.PathValue("shareId"), "share.ended")
}

// handleLeaveShare lets a recipient give up what a workspace shares with them.
func (s *Server) handleLeaveShare(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userAdmin) {
		return
	}
	s.endShare(w, r, p, p.UserID, "share.left")
}

func (s *Server) endShare(w http.ResponseWriter, r *http.Request, p *auth.Principal, userID, action string) {
	wsID := r.PathValue("workspaceId")
	if err := s.store.DeleteShare(r.Context(), wsID, userID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "share not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to end share")
		return
	}
	s.audit(r.Context(), p, action, wsID, s.userName(r.Context(), userID))
	w.WriteHeader(http.StatusNoContent)
}

// ---------------- Invites ----------------

func (s *Server) handleListInvites(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListOpenInvites(r.Context(), r.PathValue("workspaceId"), time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list invites")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invites": list})
}

func (s *Server) handleCreateInvite(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userCritical) {
		return
	}
	wsID := r.PathValue("workspaceId")
	var req struct {
		Kind       string   `json:"kind"`
		Role       string   `json:"role"`
		PersonID   string   `json:"person_id"`
		Access     string   `json:"access"`
		AccountIDs []string `json:"account_ids"`
		Email      string   `json:"email"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	inv := &domain.Invite{Kind: req.Kind, WorkspaceID: &wsID, CreatedBy: p.UserID}
	detail := ""
	switch req.Kind {
	case domain.InviteWorkspace:
		if !domain.ValidRole(req.Role) {
			writeError(w, http.StatusBadRequest, "role must be owner, editor or viewer")
			return
		}
		inv.Role, detail = req.Role, req.Role
		if req.PersonID != "" {
			if _, err := s.store.GetPerson(r.Context(), wsID, req.PersonID); err != nil {
				writeError(w, http.StatusBadRequest, "person_id does not belong to workspace")
				return
			}
			inv.PersonID = &req.PersonID
		}
	case domain.InviteShare:
		if req.Access != domain.AccessView && req.Access != domain.AccessEdit {
			writeError(w, http.StatusBadRequest, "access must be view or edit")
			return
		}
		ids := slices.Clone(req.AccountIDs)
		slices.Sort(ids)
		ids = slices.Compact(ids)
		if len(ids) == 0 || len(ids) > 500 {
			writeError(w, http.StatusBadRequest, "account_ids must list 1 to 500 accounts")
			return
		}
		inv.Access, inv.AccountIDs = req.Access, ids
		detail = req.Access + ", accounts: " + strconv.Itoa(len(ids))
	default:
		writeError(w, http.StatusBadRequest, "kind must be workspace or share")
		return
	}
	s.issueInvite(w, r, p, inv, wsID, req.Kind+": "+detail, "/invite#", req.Email)
}

// issueInvite creates the invite and answers with its secret, which is shown this once.
func (s *Server) issueInvite(w http.ResponseWriter, r *http.Request, p *auth.Principal, inv *domain.Invite, wsID, detail, page, email string) {
	if email != "" {
		if !s.mailAvailable() {
			writeError(w, http.StatusBadRequest, "this server cannot send mail; share the link instead")
			return
		}
		to, err := mail.ParseRecipient(email)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		email = to
	}
	offer, err := s.authSvc.CreateInvite(r.Context(), inv)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "account_ids contains an unknown account")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create invite")
		return
	}
	s.audit(r.Context(), p, "invite.created", wsID, detail)
	path := page + offer.Secret // in the fragment, so it never reaches a server or proxy log
	writeJSON(w, http.StatusCreated, map[string]any{
		"invite":    offer.Invite,
		"secret":    offer.Secret,
		"path":      path,
		"mail_sent": email != "" && s.sendInvite(r, p, email, path),
	})
}

func (s *Server) handleRevokeInvite(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userAdmin) {
		return
	}
	s.revokeInvite(w, r, p)
}

func (s *Server) revokeInvite(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	wsID := r.PathValue("workspaceId")
	if err := s.store.RevokeInvite(r.Context(), wsID, r.PathValue("inviteId"), time.Now().UTC()); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "invite not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to revoke invite")
		return
	}
	s.audit(r.Context(), p, "invite.revoked", wsID, "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCreateServerInvite(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var req struct {
		Email string `json:"email"`
	}
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	s.issueInvite(w, r, p, &domain.Invite{Kind: domain.InviteServer, CreatedBy: p.UserID}, "", domain.InviteServer, "/invite#", req.Email)
}

func (s *Server) handleListServerInvites(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	s.handleListInvites(w, r)
}

// allowInviteAttempt limits redemption attempts per invite, on top of the limit per IP.
func (s *Server) allowInviteAttempt(w http.ResponseWriter, secret string) bool {
	ok, retryAfter := s.inviteLimiter.Allow(auth.InviteKey(secret), time.Now().UTC())
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(retryAfter.Seconds()))))
		writeError(w, http.StatusTooManyRequests, "too many attempts for this invite; please try again later")
	}
	return ok
}

func (s *Server) handleLookupInvite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Secret string `json:"secret"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.allowInviteAttempt(w, req.Secret) {
		return
	}
	info, err := s.authSvc.LookupInvite(r.Context(), req.Secret)
	if err != nil {
		s.writeAuthError(w, err, "failed to read invite")
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// inviteAccount is the registration part of the accept and pair requests.
type inviteAccount struct {
	Secret          string `json:"secret"`
	Email           string `json:"email"`
	Password        string `json:"password"`
	DisplayName     string `json:"display_name"`
	DefaultCurrency string `json:"default_currency"`
}

func (a inviteAccount) account() auth.NewAccount {
	return auth.NewAccount{Email: a.Email, Password: a.Password, DisplayName: a.DisplayName, DefaultCurrency: a.DefaultCurrency}
}

// handleAcceptInvite joins the signed-in user, or registers a new one and signs them in.
func (s *Server) handleAcceptInvite(w http.ResponseWriter, r *http.Request) {
	if s.refuseInDemo(w) {
		return
	}
	var req inviteAccount
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.allowInviteAttempt(w, req.Secret) {
		return
	}
	userID := ""
	p, authErr := s.authSvc.AuthenticateRequest(r.Context(), r)
	if req.Email == "" {
		if authErr != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if !s.allowUserPrincipal(w, r, p, userAdmin) {
			return
		}
		userID = p.UserID
	}
	inv, u, err := s.authSvc.AcceptInvite(r.Context(), req.Secret, userID, req.account())
	if err != nil {
		s.writeAuthError(w, err, "failed to accept invite")
		return
	}
	if userID == "" {
		cookie, err := s.authSvc.StartSession(r.Context(), u.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "account created, but sign-in failed; please sign in")
			return
		}
		http.SetCookie(w, cookie)
		p = &auth.Principal{Kind: "session", UserID: u.ID}
	}
	s.auditInviteAccepted(r, p, inv)
	writeJSON(w, http.StatusOK, map[string]any{"kind": inv.Kind, "workspace_id": inv.WorkspaceID, "registered": userID == ""})
}

func (s *Server) auditInviteAccepted(r *http.Request, p *auth.Principal, inv *domain.Invite) {
	wsID := ""
	if inv.WorkspaceID != nil {
		wsID = *inv.WorkspaceID
	}
	s.audit(r.Context(), p, "invite.accepted", wsID, strings.TrimSuffix(inv.Kind+": "+inv.Role+inv.Access, ": "))
}

// handlePairInvite redeems an invite from the app: register or sign in, join and pair the
// phone in one step, answering with the device token like POST /devices/pair.
func (s *Server) handlePairInvite(w http.ResponseWriter, r *http.Request) {
	if s.refuseInDemo(w) {
		return
	}
	var req struct {
		inviteAccount
		Register bool `json:"register"`
		deviceFields
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.allowInviteAttempt(w, req.Secret) {
		return
	}
	inv, dev, token, err := s.authSvc.PairInvite(r.Context(), req.Secret, req.account(), req.Register, req.registration())
	if err != nil {
		s.writeAuthError(w, err, "failed to accept invite")
		return
	}
	p := &auth.Principal{Kind: "device", UserID: dev.UserID, DeviceID: dev.ID}
	s.auditInviteAccepted(r, p, inv)
	s.audit(r.Context(), p, "device.paired", "", dev.Name+" ("+dev.Platform+")")
	s.notifyUser(r, dev.UserID, mail.NoticeDevicePaired, dev.Name)
	writeJSON(w, http.StatusCreated, map[string]any{"device": dev, "token": token, "kind": inv.Kind, "workspace_id": inv.WorkspaceID})
}

// ---------------- Own account ----------------

func (s *Server) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userAny) {
		return
	}
	var req struct {
		DisplayName string `json:"display_name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	name, err := auth.NormalizeDisplayName(req.DisplayName)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.SetDisplayName(r.Context(), p.UserID, name); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save display name")
		return
	}
	p.DisplayName = name
	s.handleMe(w, r)
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userCritical) || s.refuseInDemo(w) {
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	raw := ""
	if c, err := r.Cookie(auth.SessionCookieName); err == nil && p.Kind == "session" {
		raw = c.Value
	}
	if err := s.authSvc.ChangePassword(r.Context(), p.Email, req.CurrentPassword, req.NewPassword, raw); err != nil {
		if errors.Is(err, auth.ErrInvalidCreds) {
			// 403, not 401: the session itself is fine, clients must not sign out.
			writeError(w, http.StatusForbidden, "current password is wrong")
			return
		}
		s.writeAuthError(w, err, "failed to change password")
		return
	}
	s.audit(r.Context(), p, "user.password_changed", "", "")
	s.notifyUser(r, p.UserID, mail.NoticePasswordChanged, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "changed"})
}

// handleRedeemPasswordReset sets a new password with a reset link.
func (s *Server) handleRedeemPasswordReset(w http.ResponseWriter, r *http.Request) {
	if s.refuseInDemo(w) {
		return
	}
	var req struct {
		Secret      string `json:"secret"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.allowInviteAttempt(w, req.Secret) {
		return
	}
	u, err := s.authSvc.ResetPassword(r.Context(), req.Secret, req.NewPassword)
	if err != nil {
		s.writeAuthError(w, err, "failed to reset password")
		return
	}
	s.audit(r.Context(), &auth.Principal{Kind: "session", UserID: u.ID}, "user.password_reset", "", "")
	s.notifyUser(r, u.ID, mail.NoticePasswordChanged, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "changed"})
}

// ---------------- Instance admin ----------------

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	list, err := s.store.ListUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list users")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": list})
}

// otherUser loads the user an admin action is about; admins cannot act on themselves here,
// which also keeps the server from losing its last admin.
func (s *Server) otherUser(w http.ResponseWriter, r *http.Request, p *auth.Principal) *domain.User {
	u, err := s.store.GetUserByID(r.Context(), r.PathValue("userId"))
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return nil
	}
	if u.ID == p.UserID {
		writeError(w, http.StatusConflict, "you cannot do this to your own account")
		return nil
	}
	return u
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if s.refuseInDemo(w) {
		return
	}
	var req struct {
		Disabled *bool `json:"disabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Disabled == nil {
		writeError(w, http.StatusBadRequest, "disabled is required")
		return
	}
	u := s.otherUser(w, r, p)
	if u == nil {
		return
	}
	if err := s.store.SetUserDisabled(r.Context(), u.ID, *req.Disabled, time.Now().UTC()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to change user")
		return
	}
	action := "user.enabled"
	if *req.Disabled {
		action = "user.disabled"
	}
	s.audit(r.Context(), p, action, "", u.Name())
	s.handleListUsers(w, r, p)
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if s.refuseInDemo(w) {
		return
	}
	u := s.otherUser(w, r, p)
	if u == nil {
		return
	}
	if err := s.store.DeleteUser(r.Context(), u.ID); err != nil {
		if errors.Is(err, store.ErrLastOwner) {
			writeError(w, http.StatusConflict, "this user is the last owner of a shared workspace; hand over ownership first")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete user")
		return
	}
	s.audit(r.Context(), p, "user.deleted", "", u.Name())
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCreateResetLink(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if s.refuseInDemo(w) {
		return
	}
	u, err := s.store.GetUserByID(r.Context(), r.PathValue("userId"))
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	s.issueInvite(w, r, p, &domain.Invite{Kind: domain.InvitePasswordReset, UserID: &u.ID, CreatedBy: p.UserID}, "", "password reset: "+u.Name(), "/reset#", "")
}
