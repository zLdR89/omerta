package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/mail"
	"github.com/zLdR89/omerta/internal/store"
)

// Device pairing, per-device tokens, biometric admin elevation and the audit log (Plan 11, ADR-0009).

const elevationRequiredMsg = "elevation_required"

// userAction is the privilege a user-level handler needs (handlers without a workspace scope).
type userAction int

const (
	userAny      userAction = iota // any signed-in user or paired device
	userAdmin                      // admin action: sessions and paired devices
	userCritical                   // critical action: sessions, or devices with a fresh elevation
)

// allowUserPrincipal gates handlers that act on behalf of the user rather than a workspace scope.
// Browser sessions always pass; paired devices act like sessions and need a biometric elevation
// only for critical actions (ADR-0009). Delegated API/MCP tokens never pass. It writes the error
// response itself.
func (s *Server) allowUserPrincipal(w http.ResponseWriter, r *http.Request, p *auth.Principal, need userAction) bool {
	if p == nil || !p.IsUser() {
		writeError(w, http.StatusForbidden, "this action requires a user session or a paired device")
		return false
	}
	if need == userAny || p.Kind == "session" {
		return true
	}
	if need == userCritical && !p.Elevated(time.Now().UTC()) {
		writeError(w, http.StatusForbidden, elevationRequiredMsg)
		return false
	}
	if r.PathValue("workspaceId") == "" { // workspace admin routes are audited by requireWorkspaceScope
		s.auditAdminAction(r, p, "")
	}
	return true
}

// auditAdminAction records state-changing admin requests made by elevated devices.
func (s *Server) auditAdminAction(r *http.Request, p *auth.Principal, workspaceID string) {
	if p == nil || p.Kind != "device" || r.Method == http.MethodGet || r.Method == http.MethodHead {
		return
	}
	pattern := r.Pattern
	if pattern == "" {
		pattern = r.Method + " " + r.URL.Path
	}
	s.audit(r.Context(), p, "admin.action", workspaceID, pattern)
}

func (s *Server) audit(ctx context.Context, p *auth.Principal, action, workspaceID, detail string) {
	if p == nil || p.UserID == "" {
		return
	}
	e := &domain.AuditEvent{UserID: p.UserID, ActorKind: p.Kind, Action: action, Detail: detail}
	if p.DeviceID != "" {
		id := p.DeviceID
		e.DeviceID = &id
	}
	if workspaceID != "" {
		e.WorkspaceID = &workspaceID
	}
	if err := s.store.CreateAuditEvent(ctx, e); err != nil {
		s.logger.Warn("audit event write failed", "action", action, "err", err)
	}
}

func (s *Server) handleCreatePairing(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userCritical) {
		return
	}
	offer, err := s.authSvc.CreatePairing(r.Context(), p.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create pairing")
		return
	}
	s.audit(r.Context(), p, "device.pairing_created", "", "")
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":         offer.Pairing.ID,
		"code":       offer.Code,
		"secret":     offer.Secret,
		"expires_at": offer.Pairing.ExpiresAt,
	})
}

func (s *Server) handleGetPairing(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userAny) {
		return
	}
	pairing, err := s.store.GetDevicePairing(r.Context(), p.UserID, r.PathValue("pairingId"))
	if err != nil {
		writeError(w, http.StatusNotFound, "pairing not found")
		return
	}
	status := "pending"
	switch {
	case pairing.UsedAt != nil:
		status = "paired"
	case !time.Now().UTC().Before(pairing.ExpiresAt):
		status = "expired"
	}
	resp := map[string]any{
		"id":         pairing.ID,
		"status":     status,
		"expires_at": pairing.ExpiresAt,
	}
	if pairing.DeviceID != nil {
		if dev, err := s.store.GetDeviceForUser(r.Context(), p.UserID, *pairing.DeviceID); err == nil {
			resp["device"] = dev
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// deviceFields describes the phone in a pairing request.
type deviceFields struct {
	Name       string `json:"name"`
	Platform   string `json:"platform"`
	Model      string `json:"model"`
	AppVersion string `json:"app_version"`
	PublicKey  string `json:"public_key"`
}

func (d deviceFields) registration() auth.DeviceRegistration {
	return auth.DeviceRegistration{Name: d.Name, Platform: d.Platform, Model: d.Model, AppVersion: d.AppVersion, PublicKey: d.PublicKey}
}

func (s *Server) handleRedeemPairing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code   string `json:"code"`
		Secret string `json:"secret"`
		deviceFields
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	credential := strings.TrimSpace(req.Secret)
	if credential == "" {
		credential = strings.TrimSpace(req.Code)
	}
	dev, token, err := s.authSvc.RedeemPairing(r.Context(), credential, req.registration())
	if err != nil {
		switch {
		case errors.Is(err, store.ErrPairingInvalid):
			writeError(w, http.StatusUnauthorized, err.Error())
		case errors.Is(err, auth.ErrInvalidPublicKey), errors.Is(err, auth.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "failed to pair device")
		}
		return
	}
	devPrincipal := &auth.Principal{Kind: "device", UserID: dev.UserID, DeviceID: dev.ID}
	s.audit(r.Context(), devPrincipal, "device.paired", "", dev.Name+" ("+dev.Platform+")")
	s.notifyUser(r, dev.UserID, mail.NoticeDevicePaired, dev.Name)
	writeJSON(w, http.StatusCreated, map[string]any{"device": dev, "token": token})
}

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userAny) {
		return
	}
	list, err := s.store.ListDevicesForUser(r.Context(), p.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list devices")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": list, "current_device_id": p.DeviceID})
}

func (s *Server) handleRenameDevice(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userAny) {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 64 {
		writeError(w, http.StatusBadRequest, "device name must be 1-64 characters")
		return
	}
	deviceID := r.PathValue("deviceId")
	if err := s.store.RenameDevice(r.Context(), p.UserID, deviceID, name); err != nil {
		writeError(w, http.StatusNotFound, "device not found")
		return
	}
	s.audit(r.Context(), p, "device.renamed", "", deviceID)
	dev, err := s.store.GetDeviceForUser(r.Context(), p.UserID, deviceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load device")
		return
	}
	writeJSON(w, http.StatusOK, dev)
}

func (s *Server) handleRevokeDevice(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	deviceID := r.PathValue("deviceId")
	// A device may always unpair itself; revoking another device is a critical action.
	self := p != nil && p.Kind == "device" && p.DeviceID == deviceID
	need := userCritical
	if self {
		need = userAny
	}
	if !s.allowUserPrincipal(w, r, p, need) {
		return
	}
	if err := s.store.RevokeDevice(r.Context(), p.UserID, deviceID, time.Now().UTC()); err != nil {
		writeError(w, http.StatusNotFound, "device not found")
		return
	}
	s.audit(r.Context(), p, "device.revoked", "", deviceID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

func (s *Server) handleRegisterDeviceKey(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	var req struct {
		PublicKey string `json:"public_key"`
		Password  string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	dev, err := s.authSvc.RegisterDeviceKey(r.Context(), p, req.PublicKey, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidCreds):
			s.audit(r.Context(), p, "device.key_refused", "", "")
			// 403, not 401: the device token itself is fine, clients must not sign out.
			writeError(w, http.StatusForbidden, "current password is wrong")
		case errors.Is(err, auth.ErrInvalidPublicKey):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeElevationError(w, err)
		}
		return
	}
	s.audit(r.Context(), p, "device.key_registered", "", dev.Name)
	writeJSON(w, http.StatusOK, dev)
}

func (s *Server) handleElevationChallenge(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	challenge, exp, err := s.authSvc.CreateElevationChallenge(r.Context(), p)
	if err != nil {
		writeElevationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"challenge":  challenge,
		"message":    string(auth.ElevationMessage(p.DeviceID, challenge)),
		"expires_at": exp,
	})
}

func (s *Server) handleCompleteElevation(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	var req struct {
		Challenge string `json:"challenge"`
		Signature string `json:"signature"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	until, err := s.authSvc.CompleteElevation(r.Context(), p, req.Challenge, req.Signature)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidSignature) {
			s.audit(r.Context(), p, "device.elevation_failed", "", "")
		}
		writeElevationError(w, err)
		return
	}
	s.audit(r.Context(), p, "device.elevated", "", "until "+until.Format(time.RFC3339))
	writeJSON(w, http.StatusOK, map[string]any{"elevated_until": until})
}

func (s *Server) handleDropElevation(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if err := s.authSvc.DropElevation(r.Context(), p); err != nil {
		writeElevationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "dropped"})
}

func writeElevationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrForbidden):
		writeError(w, http.StatusForbidden, "elevation is only available to paired devices")
	case errors.Is(err, auth.ErrNoBiometricKey):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, auth.ErrInvalidSignature):
		// 403, not 401: the device token itself is still valid, so clients
		// must not treat a failed biometric signature as a revoked session.
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, auth.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, "unauthorized")
	default:
		writeError(w, http.StatusInternalServerError, "elevation failed")
	}
}

func (s *Server) handleListAuditEvents(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userAny) {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	events, err := s.store.ListAuditEvents(r.Context(), p.UserID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list audit events")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}
