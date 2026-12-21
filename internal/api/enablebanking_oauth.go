package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/connector/enablebanking"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/store"
)

const oauthStateTTL = 15 * time.Minute

// EnableBankingAppAAD binds encrypted Enable Banking private keys to workspace & app record ID.
func EnableBankingAppAAD(workspaceID, appRecordID string) string {
	return fmt.Sprintf("workspace:%s:eb_app:%s", workspaceID, appRecordID)
}

func computeCallbackURL(r *http.Request) string {
	scheme := "http"
	if proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); proto != "" {
		scheme = strings.ToLower(strings.Split(proto, ",")[0])
	} else if r.TLS != nil {
		scheme = "https"
	}
	host := strings.TrimSpace(r.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = strings.TrimSpace(r.Host)
	}
	if host == "" {
		host = "127.0.0.1:8080"
	}
	return fmt.Sprintf("%s://%s/api/v1/connections/enable-banking/callback", scheme, host)
}

// ---------------- Enable Banking Key Generator & Reusable App Credentials ----------------

func (s *Server) handleEnableBankingGenerateKey(w http.ResponseWriter, r *http.Request) {
	if s.vault == nil {
		writeError(w, http.StatusInternalServerError, "secret vault not configured")
		return
	}
	wsID := r.PathValue("workspaceId")

	var req struct {
		Name        string `json:"name"`
		AppID       string `json:"app_id"`
		RedirectURL string `json:"redirect_url"`
	}
	// Body is optional; ignore EOF on empty body.
	if r.Body != nil {
		_ = decodeJSON(r, &req)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "Enable Banking App"
	}
	cbURL := strings.TrimSpace(req.RedirectURL)
	if cbURL == "" {
		cbURL = computeCallbackURL(r)
	} else if err := validateRedirectURL(cbURL); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	bits := s.ebRSAKeyBits
	if bits < 2048 {
		bits = 4096
	}
	kp, err := enablebanking.GenerateRSAKeyPairAndCert("omerta-enable-banking", bits)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate RSA key pair")
		return
	}

	appRecordID := uuid.NewString()
	encKey, err := s.vault.EncryptString(kp.PrivateKeyPEM, EnableBankingAppAAD(wsID, appRecordID))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to encrypt generated private key")
		return
	}

	app := &domain.EnableBankingApp{
		ID:                  appRecordID,
		WorkspaceID:         wsID,
		Name:                name,
		AppID:               strings.TrimSpace(req.AppID),
		CertificatePEM:      kp.CertificatePEM,
		EncryptedPrivateKey: encKey,
		HasPrivateKey:       true,
		RedirectURL:         cbURL,
	}
	if err := s.store.CreateEnableBankingApp(r.Context(), app); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to persist Enable Banking app key")
		return
	}

	// Security invariant: NEVER return the generated private key in the response.
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":              app.ID,
		"name":            app.Name,
		"app_id":          app.AppID,
		"certificate_pem": app.CertificatePEM,
		"callback_url":    app.RedirectURL,
		"has_private_key": true,
		"created_at":      app.CreatedAt,
	})
}

func (s *Server) handleListEnableBankingApps(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	var apps []domain.EnableBankingApp
	var err error
	if p, ok := auth.PrincipalFromContext(r.Context()); ok && p.UserID != "" {
		apps, err = s.store.ListEnableBankingAppsForUser(r.Context(), p.UserID, wsID)
	} else {
		apps, err = s.store.ListEnableBankingApps(r.Context(), wsID)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list Enable Banking apps")
		return
	}
	if apps == nil {
		apps = []domain.EnableBankingApp{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"apps":                 apps,
		"recommended_callback": computeCallbackURL(r),
	})
}

func (s *Server) handleCreateEnableBankingApp(w http.ResponseWriter, r *http.Request) {
	if s.vault == nil {
		writeError(w, http.StatusInternalServerError, "secret vault not configured")
		return
	}
	wsID := r.PathValue("workspaceId")
	var req struct {
		Name           string `json:"name"`
		AppID          string `json:"app_id"`
		PrivateKeyPEM  string `json:"private_key_pem"`
		CertificatePEM string `json:"certificate_pem"`
		RedirectURL    string `json:"redirect_url"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.PrivateKeyPEM) == "" {
		writeError(w, http.StatusBadRequest, "private_key_pem is required")
		return
	}
	if _, err := enablebanking.ParseRSAPrivateKey([]byte(req.PrivateKeyPEM)); err != nil {
		writeError(w, http.StatusBadRequest, "invalid RSA private_key_pem")
		return
	}
	cbURL := strings.TrimSpace(req.RedirectURL)
	if cbURL == "" {
		cbURL = computeCallbackURL(r)
	} else if err := validateRedirectURL(cbURL); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "Enable Banking App"
	}

	appRecordID := uuid.NewString()
	encKey, err := s.vault.EncryptString(req.PrivateKeyPEM, EnableBankingAppAAD(wsID, appRecordID))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to encrypt private key")
		return
	}
	app := &domain.EnableBankingApp{
		ID:                  appRecordID,
		WorkspaceID:         wsID,
		Name:                name,
		AppID:               strings.TrimSpace(req.AppID),
		CertificatePEM:      strings.TrimSpace(req.CertificatePEM),
		EncryptedPrivateKey: encKey,
		HasPrivateKey:       true,
		RedirectURL:         cbURL,
	}
	if err := s.store.CreateEnableBankingApp(r.Context(), app); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save Enable Banking app")
		return
	}
	writeJSON(w, http.StatusCreated, app)
}

func (s *Server) handleUpdateEnableBankingApp(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	appRef := r.PathValue("appRef")
	existing, err := s.store.GetEnableBankingApp(r.Context(), wsID, appRef)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "enable banking app not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load Enable Banking app")
		return
	}

	var req struct {
		Name        *string `json:"name"`
		AppID       *string `json:"app_id"`
		RedirectURL *string `json:"redirect_url"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		existing.Name = strings.TrimSpace(*req.Name)
	}
	if req.AppID != nil {
		existing.AppID = strings.TrimSpace(*req.AppID)
	}
	if req.RedirectURL != nil {
		u := strings.TrimSpace(*req.RedirectURL)
		if u != "" {
			if err := validateRedirectURL(u); err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
		}
		existing.RedirectURL = u
	}

	if err := s.store.UpdateEnableBankingApp(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update Enable Banking app")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) handleDeleteEnableBankingApp(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteEnableBankingApp(r.Context(), r.PathValue("workspaceId"), r.PathValue("appRef")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "enable banking app not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete Enable Banking app")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleEnableBankingListASPSPs(w http.ResponseWriter, r *http.Request) {
	if s.vault == nil {
		writeError(w, http.StatusInternalServerError, "secret vault not configured")
		return
	}
	wsID := r.PathValue("workspaceId")
	country := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("country")))
	if country == "" {
		country = "DE"
	}
	if len(country) != 2 {
		writeError(w, http.StatusBadRequest, "country must be a 2-letter ISO code")
		return
	}

	if s.sysInfo.DemoMode || s.sysInfo.DemoSandbox {
		writeJSON(w, http.StatusOK, map[string]any{
			"country": country,
			"app_ref": "demo-sandbox-app",
			"aspsps": []enablebanking.ASPSP{
				{Name: "C24 Bank", Country: country, BIC: "C24BDEFFXXX"},
				{Name: "Commerzbank", Country: country, BIC: "COBADEFFXXX"},
				{Name: "DKB", Country: country, BIC: "BYLADEM1001"},
				{Name: "ING", Country: country, BIC: "INGDDEFFXXX"},
				{Name: "N26 Bank", Country: country, BIC: "NTSBDEB1XXX"},
				{Name: "Revolut Business", Country: country, BIC: "REVOLT21XXX"},
			},
			"simulated": true,
		})
		return
	}

	appRef := strings.TrimSpace(r.URL.Query().Get("app_ref"))
	p, _ := auth.PrincipalFromContext(r.Context())
	var app *domain.EnableBankingApp
	var err error
	if appRef != "" {
		if p.UserID != "" {
			app, err = s.store.GetEnableBankingAppForUser(r.Context(), p.UserID, appRef)
		} else {
			app, err = s.store.GetEnableBankingApp(r.Context(), wsID, appRef)
		}
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "enable banking app not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to load Enable Banking app")
			return
		}
	} else {
		var apps []domain.EnableBankingApp
		var listErr error
		if p.UserID != "" {
			apps, listErr = s.store.ListEnableBankingAppsForUser(r.Context(), p.UserID, wsID)
		} else {
			apps, listErr = s.store.ListEnableBankingApps(r.Context(), wsID)
		}
		if listErr != nil {
			writeError(w, http.StatusInternalServerError, "failed to list Enable Banking apps")
			return
		}
		for i := range apps {
			if strings.TrimSpace(apps[i].AppID) != "" && apps[i].EncryptedPrivateKey != "" {
				app = &apps[i]
				break
			}
		}
		if app == nil {
			writeError(w, http.StatusBadRequest, "no configured Enable Banking app with app_id found; save app credentials first")
			return
		}
	}

	if strings.TrimSpace(app.AppID) == "" {
		writeError(w, http.StatusBadRequest, "enable banking app_id is not set on this credential yet")
		return
	}
	privPEM, err := s.vault.DecryptString(app.EncryptedPrivateKey, EnableBankingAppAAD(app.WorkspaceID, app.ID))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to decrypt Enable Banking app private key")
		return
	}

	client, err := enablebanking.NewClient(app.AppID, []byte(privPEM), s.ebBaseURL, s.ebHTTPClient)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	aspsps, err := client.ListASPSPs(r.Context(), country)
	if err != nil {
		s.logger.Warn("enable banking list ASPSPs failed", "workspace_id", wsID, "country", country)
		writeError(w, http.StatusBadGateway, "failed to fetch bank list from Enable Banking (check app_id and certificate)")
		return
	}
	sort.Slice(aspsps, func(i, j int) bool {
		return strings.ToLower(aspsps[i].Name) < strings.ToLower(aspsps[j].Name)
	})
	if aspsps == nil {
		aspsps = []enablebanking.ASPSP{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"country": country,
		"app_ref": app.ID,
		"aspsps":  aspsps,
	})
}

// ---------------- Enable Banking OAuth2 Authorize & Callback ----------------

type enableBankingAuthorizeRequest struct {
	Name              string `json:"name"`
	AppRef            string `json:"app_ref"`
	AppID             string `json:"app_id"`
	PrivateKeyPEM     string `json:"private_key_pem"`
	ASPSPName         string `json:"aspsp_name"`
	Country           string `json:"country"`
	PSUType           string `json:"psu_type"`
	RedirectURL       string `json:"redirect_url"`
	RenewConnectionID string `json:"renew_connection_id"`
}

func (s *Server) handleEnableBankingAuthorize(w http.ResponseWriter, r *http.Request) {
	if s.vault == nil {
		writeError(w, http.StatusInternalServerError, "secret vault not configured")
		return
	}

	wsID := r.PathValue("workspaceId")
	var req enableBankingAuthorizeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	req.AppRef = strings.TrimSpace(req.AppRef)
	req.AppID = strings.TrimSpace(req.AppID)
	req.ASPSPName = strings.TrimSpace(req.ASPSPName)
	req.Country = strings.ToUpper(strings.TrimSpace(req.Country))
	req.PSUType = strings.ToLower(strings.TrimSpace(req.PSUType))
	req.RedirectURL = strings.TrimSpace(req.RedirectURL)
	req.Name = strings.TrimSpace(req.Name)
	req.RenewConnectionID = strings.TrimSpace(req.RenewConnectionID)

	// Optional: reuse saved Enable Banking app credentials (including across user's workspaces).
	pAuth, _ := auth.PrincipalFromContext(r.Context())
	if req.AppRef != "" {
		var app *domain.EnableBankingApp
		var err error
		if pAuth.UserID != "" {
			app, err = s.store.GetEnableBankingAppForUser(r.Context(), pAuth.UserID, req.AppRef)
		} else {
			app, err = s.store.GetEnableBankingApp(r.Context(), wsID, req.AppRef)
		}
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "enable banking app_ref not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to load Enable Banking app")
			return
		}
		privPEM, err := s.vault.DecryptString(app.EncryptedPrivateKey, EnableBankingAppAAD(app.WorkspaceID, app.ID))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to decrypt Enable Banking app key")
			return
		}
		req.PrivateKeyPEM = privPEM
		if req.AppID == "" {
			req.AppID = strings.TrimSpace(app.AppID)
		} else if strings.TrimSpace(app.AppID) == "" {
			// Save app_id back on the reusable app record for future banks/renewals.
			app.AppID = req.AppID
			_ = s.store.UpdateEnableBankingApp(r.Context(), app)
		}
		if req.RedirectURL == "" && app.RedirectURL != "" {
			req.RedirectURL = app.RedirectURL
		}
	} else if req.AppID == "" && strings.TrimSpace(req.PrivateKeyPEM) == "" && req.RenewConnectionID == "" && pAuth.UserID != "" {
		if apps, err := s.store.ListEnableBankingAppsForUser(r.Context(), pAuth.UserID, wsID); err == nil {
			for i := range apps {
				if strings.TrimSpace(apps[i].AppID) != "" && apps[i].EncryptedPrivateKey != "" {
					if privPEM, decErr := s.vault.DecryptString(apps[i].EncryptedPrivateKey, EnableBankingAppAAD(apps[i].WorkspaceID, apps[i].ID)); decErr == nil {
						req.AppID = strings.TrimSpace(apps[i].AppID)
						req.PrivateKeyPEM = privPEM
						if req.RedirectURL == "" && apps[i].RedirectURL != "" {
							req.RedirectURL = apps[i].RedirectURL
						}
						break
					}
				}
			}
		}
	}

	// Optional: renew consent for an existing Enable Banking connection without duplicating it.
	var renewConn *domain.Connection
	if req.RenewConnectionID != "" {
		existingConn, err := s.store.GetConnection(r.Context(), wsID, req.RenewConnectionID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "connection to renew not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to load connection to renew")
			return
		}
		renewConn = existingConn
		if (req.AppID == "" || strings.TrimSpace(req.PrivateKeyPEM) == "") && existingConn.EncryptedConfig != "" {
			plainCfg, err := s.vault.DecryptString(existingConn.EncryptedConfig, connector.ConnectionAAD(wsID, existingConn.ID))
			if err == nil {
				var storedCfg enablebanking.Config
				if json.Unmarshal([]byte(plainCfg), &storedCfg) == nil {
					if req.AppID == "" {
						req.AppID = storedCfg.AppID
					}
					if strings.TrimSpace(req.PrivateKeyPEM) == "" {
						req.PrivateKeyPEM = storedCfg.PrivateKeyPEM
					}
				}
			}
		}
		if req.Name == "" {
			req.Name = existingConn.Name
		}
	}

	if req.RedirectURL == "" {
		req.RedirectURL = computeCallbackURL(r)
	}

	if s.sysInfo.DemoMode || s.sysInfo.DemoSandbox {
		if req.ASPSPName == "" {
			req.ASPSPName = "Demo Sandbox Bank"
		}
		if req.Name == "" {
			req.Name = req.ASPSPName
		}
		var conn *domain.Connection
		if renewConn != nil {
			conn = renewConn
			renewed := time.Now().UTC().AddDate(0, 0, 90)
			conn.ConsentExpiresAt = &renewed
			conn.Status = "active"
			_ = s.store.UpdateConnection(r.Context(), conn)
		} else {
			renewed := time.Now().UTC().AddDate(0, 0, 90)
			conn = &domain.Connection{
				WorkspaceID:      wsID,
				Provider:         enablebanking.ProviderName,
				Name:             req.Name,
				Status:           "active",
				ConsentExpiresAt: &renewed,
			}
			if err := s.store.CreateConnection(r.Context(), conn); err != nil {
				writeError(w, http.StatusInternalServerError, "failed to create simulated sandbox connection")
				return
			}
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"connection_id":     conn.ID,
			"authorization_url": "/settings/connections?linked=1&demo_simulated=1&connection=" + url.QueryEscape(conn.ID),
			"state":             "demo-sandbox-simulated",
			"simulated":         true,
		})
		return
	}

	if req.AppID == "" || strings.TrimSpace(req.PrivateKeyPEM) == "" {
		writeError(w, http.StatusBadRequest, "app_id and private_key_pem (or app_ref) are required")
		return
	}
	if req.ASPSPName == "" || len(req.Country) != 2 {
		writeError(w, http.StatusBadRequest, "aspsp_name and 2-letter ISO country code are required")
		return
	}
	if req.Name == "" {
		req.Name = req.ASPSPName
	}
	if req.PSUType == "" {
		req.PSUType = "personal"
	}
	if req.PSUType != "personal" && req.PSUType != "business" {
		writeError(w, http.StatusBadRequest, "psu_type must be personal or business")
		return
	}
	if err := validateRedirectURL(req.RedirectURL); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	client, err := enablebanking.NewClient(req.AppID, []byte(req.PrivateKeyPEM), s.ebBaseURL, s.ebHTTPClient)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	state, err := generateOAuthState()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate authorization state")
		return
	}

	authResp, err := client.StartAuthorization(r.Context(), enablebanking.AuthRequest{
		Access: enablebanking.AuthAccess{
			Balances:     true,
			Transactions: true,
		},
		ASPSP: enablebanking.ASPSPRef{
			Name:    req.ASPSPName,
			Country: req.Country,
		},
		State:       state,
		RedirectURL: req.RedirectURL,
		PSUType:     req.PSUType,
	})
	if err != nil {
		s.logger.Warn("enable banking start authorization failed", "workspace_id", wsID, "aspsp", req.ASPSPName, "country", req.Country)
		writeError(w, http.StatusBadGateway, "failed to initiate Enable Banking authorization")
		return
	}

	var conn *domain.Connection
	createdNew := false
	if renewConn != nil {
		conn = renewConn
	} else {
		conn = &domain.Connection{
			WorkspaceID: wsID,
			Provider:    enablebanking.ProviderName,
			Name:        req.Name,
			Status:      "pending",
		}
		if err := s.store.CreateConnection(r.Context(), conn); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create pending connection")
			return
		}
		createdNew = true
	}

	cfgBytes, err := json.Marshal(enablebanking.Config{
		AppID:         req.AppID,
		PrivateKeyPEM: req.PrivateKeyPEM,
		BaseURL:       s.ebBaseURL,
	})
	if err != nil {
		if createdNew {
			_ = s.store.DeleteConnection(r.Context(), wsID, conn.ID)
		}
		writeError(w, http.StatusInternalServerError, "failed to encode connection config")
		return
	}

	encCfg, err := s.vault.EncryptString(string(cfgBytes), connector.ConnectionAAD(wsID, conn.ID))
	if err != nil {
		if createdNew {
			_ = s.store.DeleteConnection(r.Context(), wsID, conn.ID)
		}
		writeError(w, http.StatusInternalServerError, "failed to encrypt connection config")
		return
	}
	conn.EncryptedConfig = encCfg
	conn.HasConfig = true
	if err := s.store.UpdateConnection(r.Context(), conn); err != nil {
		if createdNew {
			_ = s.store.DeleteConnection(r.Context(), wsID, conn.ID)
		}
		writeError(w, http.StatusInternalServerError, "failed to persist encrypted connection config")
		return
	}

	now := time.Now().UTC()
	_ = s.store.DeleteExpiredOAuthStates(r.Context(), now)

	oauthState := &domain.OAuthState{
		State:        state,
		WorkspaceID:  wsID,
		ConnectionID: conn.ID,
		ExpiresAt:    now.Add(oauthStateTTL),
		CreatedAt:    now,
	}
	if p, ok := auth.PrincipalFromContext(r.Context()); ok && p.Kind == "device" {
		devID := p.DeviceID
		oauthState.DeviceID = &devID
	}
	if err := s.store.CreateOAuthState(r.Context(), oauthState); err != nil {
		if createdNew {
			_ = s.store.DeleteConnection(r.Context(), wsID, conn.ID)
		}
		writeError(w, http.StatusInternalServerError, "failed to persist authorization state")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{
		"connection_id":     conn.ID,
		"authorization_url": authResp.URL,
		"state":             state,
	})
}

func (s *Server) handleEnableBankingCallback(w http.ResponseWriter, r *http.Request) {
	// Consents started from a paired mobile device are handed back to the app, which completes
	// them with the same device token (ADR-0009). Nothing is consumed here.
	if pending, err := s.store.GetOAuthState(r.Context(), strings.TrimSpace(r.URL.Query().Get("state"))); err == nil && pending.DeviceID != nil {
		q := url.Values{}
		for _, k := range []string{"state", "code", "error"} {
			if v := strings.TrimSpace(r.URL.Query().Get(k)); v != "" {
				q.Set(k, v)
			}
		}
		target := mobileEnableBankingCallbackURL + "?" + q.Encode()
		w.Header().Set("Location", target)
		s.writeCallbackHTML(w, http.StatusSeeOther, callbackPageData{
			OK:          true,
			Title:       "Return to the Omerta app",
			Message:     "Bank authorization finished. Return to the Omerta app to complete linking.",
			RedirectURL: target,
		})
		return
	}

	// Require an active HttpOnly user session cookie to prevent login-CSRF.
	cookie, err := r.Cookie(auth.SessionCookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		s.writeCallbackHTML(w, http.StatusUnauthorized, callbackPageData{
			OK:      false,
			Title:   "Authentication Required",
			Message: "An active Omerta browser session is required to complete bank linking. Please log in to Omerta and retry.",
		})
		return
	}
	principal, err := s.authSvc.AuthenticateSession(r.Context(), strings.TrimSpace(cookie.Value))
	if err != nil {
		s.writeCallbackHTML(w, http.StatusUnauthorized, callbackPageData{
			OK:      false,
			Title:   "Session Expired",
			Message: "Your Omerta session is invalid or expired. Please log in again and restart bank linking.",
		})
		return
	}

	q := r.URL.Query()
	if oauthErr := strings.TrimSpace(q.Get("error")); oauthErr != "" {
		s.writeCallbackHTML(w, http.StatusBadRequest, callbackPageData{
			OK:      false,
			Title:   "Bank Authorization Cancelled",
			Message: "The bank authorization flow did not complete (" + oauthErr + "). No changes were saved.",
		})
		return
	}

	state := strings.TrimSpace(q.Get("state"))
	code := strings.TrimSpace(q.Get("code"))
	if state == "" || code == "" {
		s.writeCallbackHTML(w, http.StatusBadRequest, callbackPageData{
			OK:      false,
			Title:   "Invalid Callback Request",
			Message: "Both state and authorization code parameters are required.",
		})
		return
	}

	pending, err := s.store.GetOAuthState(r.Context(), state)
	if err != nil {
		s.writeCallbackHTML(w, http.StatusBadRequest, callbackPageData{
			OK:      false,
			Title:   "Invalid Authorization State",
			Message: "The authorization state is unknown, expired, or has already been used.",
		})
		return
	}

	if err := s.authSvc.AuthorizeWorkspace(r.Context(), principal, pending.WorkspaceID, auth.ScopeAdmin); err != nil {
		s.writeCallbackHTML(w, http.StatusForbidden, callbackPageData{
			OK:      false,
			Title:   "Access Denied",
			Message: "Your session does not have admin permission for the target workspace.",
		})
		return
	}

	consumed, err := s.store.ConsumeOAuthState(r.Context(), state, time.Now().UTC())
	if err != nil {
		msg := "The authorization state is invalid or has already been used."
		if errors.Is(err, store.ErrOAuthStateExpired) {
			msg = "The authorization state has expired (15-minute limit). Please start bank linking again."
		}
		s.writeCallbackHTML(w, http.StatusBadRequest, callbackPageData{
			OK:      false,
			Title:   "Authorization State Rejected",
			Message: msg,
		})
		return
	}

	res, status, failPage := s.finishEnableBankingLink(r.Context(), consumed, code)
	if failPage != nil {
		s.writeCallbackHTML(w, status, *failPage)
		return
	}
	conn := res.Conn

	redirectTarget := "/settings/connections?linked=1&connection=" + url.QueryEscape(conn.ID)
	w.Header().Set("Location", redirectTarget)
	s.writeCallbackHTML(w, http.StatusSeeOther, callbackPageData{
		OK:             true,
		Title:          "Bank Connected (Read-Only AIS)",
		Message:        "Your read-only bank connection has been encrypted and activated in Omerta.",
		ConnectionName: conn.Name,
		AccountsCount:  res.AccountsCount,
		ConsentUntil:   res.ConsentUntil,
		SyncSummary:    res.SyncSummary,
		RedirectURL:    redirectTarget,
	})
}

// ebLinkResult summarizes a completed Enable Banking consent exchange.
type ebLinkResult struct {
	Conn          *domain.Connection
	AccountsCount int
	ConsentUntil  string
	SyncSummary   string
}

// finishEnableBankingLink exchanges the authorization code for an AIS session, stores it encrypted,
// activates the connection and runs the initial sync. On failure it returns an error page payload.
func (s *Server) finishEnableBankingLink(ctx context.Context, consumed *domain.OAuthState, code string) (*ebLinkResult, int, *callbackPageData) {
	if s.vault == nil {
		return nil, http.StatusInternalServerError, &callbackPageData{
			OK:      false,
			Title:   "Configuration Error",
			Message: "Encryption vault is not configured.",
		}
	}

	conn, err := s.store.GetConnection(ctx, consumed.WorkspaceID, consumed.ConnectionID)
	if err != nil {
		return nil, http.StatusNotFound, &callbackPageData{
			OK:      false,
			Title:   "Connection Not Found",
			Message: "The pending bank connection could not be located.",
		}
	}

	plainCfg, err := s.vault.DecryptString(conn.EncryptedConfig, connector.ConnectionAAD(consumed.WorkspaceID, conn.ID))
	if err != nil {
		return nil, http.StatusInternalServerError, &callbackPageData{
			OK:      false,
			Title:   "Decryption Failed",
			Message: "Unable to decrypt the pending connection credentials.",
		}
	}

	var cfg enablebanking.Config
	if err := json.Unmarshal([]byte(plainCfg), &cfg); err != nil {
		return nil, http.StatusInternalServerError, &callbackPageData{
			OK:      false,
			Title:   "Configuration Error",
			Message: "Stored connection configuration could not be decoded.",
		}
	}

	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = s.ebBaseURL
	}
	client, err := enablebanking.NewClient(cfg.AppID, []byte(cfg.PrivateKeyPEM), baseURL, s.ebHTTPClient)
	if err != nil {
		return nil, http.StatusInternalServerError, &callbackPageData{
			OK:      false,
			Title:   "Connector Initialization Failed",
			Message: "Stored connector key could not be initialized.",
		}
	}

	sess, err := client.CreateSession(ctx, code)
	if err != nil {
		conn.Status = "error"
		_ = s.store.UpdateConnection(ctx, conn)
		s.logger.Warn("enable banking session exchange failed", "workspace_id", consumed.WorkspaceID, "connection_id", conn.ID)
		return nil, http.StatusBadGateway, &callbackPageData{
			OK:      false,
			Title:   "Bank Session Exchange Failed",
			Message: "Enable Banking rejected the authorization code or was unreachable. Please retry linking.",
		}
	}

	cfg.SessionID = sess.SessionID
	cfg.Accounts = sess.Accounts
	updatedCfgBytes, err := json.Marshal(cfg)
	if err != nil {
		return nil, http.StatusInternalServerError, &callbackPageData{
			OK:      false,
			Title:   "Persistence Failed",
			Message: "Unable to serialize updated connection configuration.",
		}
	}
	encCfg, err := s.vault.EncryptString(string(updatedCfgBytes), connector.ConnectionAAD(consumed.WorkspaceID, conn.ID))
	if err != nil {
		return nil, http.StatusInternalServerError, &callbackPageData{
			OK:      false,
			Title:   "Encryption Failed",
			Message: "Unable to encrypt updated bank session.",
		}
	}

	if sess.Access.ValidUntil != "" {
		if t, parseErr := time.Parse(time.RFC3339Nano, sess.Access.ValidUntil); parseErr == nil {
			u := t.UTC()
			conn.ConsentExpiresAt = &u
		} else if t, parseErr := time.Parse(time.RFC3339, sess.Access.ValidUntil); parseErr == nil {
			u := t.UTC()
			conn.ConsentExpiresAt = &u
		}
	}
	conn.EncryptedConfig = encCfg
	conn.HasConfig = true
	conn.Status = "active"
	if err := s.store.UpdateConnection(ctx, conn); err != nil {
		return nil, http.StatusInternalServerError, &callbackPageData{
			OK:      false,
			Title:   "Persistence Failed",
			Message: "Unable to update bank connection record.",
		}
	}

	syncSummary := "Initial read-only sync queued."
	if s.syncSvc != nil {
		run, syncErr := s.syncSvc.SyncConnection(ctx, consumed.WorkspaceID, conn.ID)
		if syncErr != nil {
			s.logger.Warn("initial enable banking sync failed after callback", "workspace_id", consumed.WorkspaceID, "connection_id", conn.ID, "error", syncErr)
			syncSummary = "Bank session stored encrypted; initial sync encountered a transient error and can be retried."
		} else if run != nil {
			syncSummary = fmt.Sprintf("Initial read-only sync completed (%d transactions added, %d updated).", run.TransactionsAdded, run.TransactionsUpdated)
		}
	}

	consentNote := ""
	if conn.ConsentExpiresAt != nil {
		consentNote = conn.ConsentExpiresAt.UTC().Format("2006-01-02")
	}

	return &ebLinkResult{Conn: conn, AccountsCount: len(sess.Accounts), ConsentUntil: consentNote, SyncSummary: syncSummary}, http.StatusOK, nil
}

func validateRedirectURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u == nil {
		return errors.New("redirect_url must be a valid HTTP(S) URL")
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return errors.New("redirect_url must use https or http scheme")
	}
	if strings.TrimSpace(u.Host) == "" {
		return errors.New("redirect_url must include a host")
	}
	return nil
}

func generateOAuthState() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

type callbackPageData struct {
	OK             bool
	Title          string
	Message        string
	ConnectionName string
	AccountsCount  int
	ConsentUntil   string
	SyncSummary    string
	RedirectURL    string
}

var callbackHTMLTemplate = template.Must(template.New("callback").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Omerta — {{.Title}}</title>
  <style>
    body { font-family: system-ui, -apple-system, sans-serif; background: #0b0e19; color: #e5e3ed; margin: 0; padding: 2rem; display: flex; justify-content: center; }
    main { max-width: 34rem; width: 100%; background: #1a212d; border: 1px solid #3c3c44; border-radius: 1rem; padding: 1.75rem; }
    h1 { font-size: 1.25rem; margin: 0 0 0.75rem; color: {{if .OK}}#51dba4{{else}}#f43e5c{{end}}; }
    p { line-height: 1.5; margin: 0.5rem 0; color: #cac7d6; }
    dl { margin: 1rem 0 0; display: grid; grid-template-columns: auto 1fr; gap: 0.4rem 1rem; font-size: 0.92rem; }
    dt { color: #cac7d6; }
    dd { margin: 0; color: #e5e3ed; font-weight: 500; }
    a.btn { display: inline-block; margin-top: 1.25rem; padding: 0.6rem 1.1rem; border-radius: 0.75rem; background: #d4ae61; color: #0b0e19; font-weight: 600; text-decoration: none; }
    footer { margin-top: 1.25rem; font-size: 0.8rem; color: #9491a1; }
  </style>
</head>
<body>
  <main>
    <h1>{{.Title}}</h1>
    <p>{{.Message}}</p>
    {{if .OK}}
    <dl>
      <dt>Connection</dt><dd>{{.ConnectionName}}</dd>
      <dt>Mode</dt><dd>Read-Only AIS (Balances &amp; Transactions)</dd>
      <dt>Linked Accounts</dt><dd>{{.AccountsCount}}</dd>
      {{if .ConsentUntil}}<dt>Consent Valid Until</dt><dd>{{.ConsentUntil}} (UTC)</dd>{{end}}
      <dt>Sync Status</dt><dd>{{.SyncSummary}}</dd>
    </dl>
    {{if .RedirectURL}}<a class="btn" href="{{.RedirectURL}}">Return to Omerta Settings</a>{{end}}
    <footer>Sensitive identifiers, keys, and tokens are never displayed here.</footer>
    {{else}}
    <a class="btn" href="/settings/connections">Back to Omerta</a>
    {{end}}
  </main>
</body>
</html>
`))

func (s *Server) writeCallbackHTML(w http.ResponseWriter, status int, data callbackPageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.WriteHeader(status)
	_ = callbackHTMLTemplate.Execute(w, data)
}

// mobileEnableBankingCallbackURL is the app deep link that receives device-initiated consents.
const mobileEnableBankingCallbackURL = "omerta://enable-banking/callback"

// handleEnableBankingComplete finishes a consent started by a paired device. The OAuth state is
// bound to the initiating device, so only that device's token can complete it (login-CSRF safe
// without a browser cookie).
func (s *Server) handleEnableBankingComplete(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p == nil || p.Kind != "device" {
		writeError(w, http.StatusForbidden, "only paired devices complete app-initiated bank consents; browsers use the callback")
		return
	}
	var req struct {
		State string `json:"state"`
		Code  string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	wsID := r.PathValue("workspaceId")
	pending, err := s.store.GetOAuthState(r.Context(), strings.TrimSpace(req.State))
	if err != nil || pending.DeviceID == nil || *pending.DeviceID != p.DeviceID || pending.WorkspaceID != wsID || strings.TrimSpace(req.Code) == "" {
		writeError(w, http.StatusBadRequest, "authorization state is unknown, expired, already used, or bound to another device")
		return
	}
	consumed, err := s.store.ConsumeOAuthState(r.Context(), pending.State, time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusBadRequest, "authorization state is invalid, expired, or already used")
		return
	}
	res, status, failPage := s.finishEnableBankingLink(r.Context(), consumed, strings.TrimSpace(req.Code))
	if failPage != nil {
		writeError(w, status, failPage.Message)
		return
	}
	s.audit(r.Context(), p, "connection.linked", wsID, res.Conn.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"connection":     res.Conn,
		"accounts_count": res.AccountsCount,
		"consent_until":  res.ConsentUntil,
		"sync_summary":   res.SyncSummary,
	})
}
