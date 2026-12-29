package api

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zLdR89/omerta/internal/auth"
)

type pairingResp struct {
	ID     string `json:"id"`
	Code   string `json:"code"`
	Secret string `json:"secret"`
}

type pairResp struct {
	Device struct {
		ID              string `json:"id"`
		Name            string `json:"name"`
		Platform        string `json:"platform"`
		HasBiometricKey bool   `json:"has_biometric_key"`
	} `json:"device"`
	Token string `json:"token"`
}

func decodeBody[T any](t *testing.T, body []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("decode %s: %v", string(body), err)
	}
	return v
}

func newDeviceKey(t *testing.T) (*ecdsa.PrivateKey, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return key, base64.StdEncoding.EncodeToString(der)
}

func signElevation(t *testing.T, key *ecdsa.PrivateKey, msg string) string {
	t.Helper()
	digest := sha256.Sum256([]byte(msg))
	sig, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(sig)
}

func TestDevicePairingTokensElevationAndAudit(t *testing.T) {
	srv, _ := newTestAPIServer(t)
	h := srv.Handler()
	wsID, cookie := registerAndLogin(t, h, "owner@example.test", "correct-horse-battery", "Personal")

	// Pairing requires authentication.
	if rec := doJSONReq(t, h, http.MethodPost, "/api/v1/devices/pairings", nil, nil, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated pairing creation: %d", rec.Code)
	}
	rec := doJSONReq(t, h, http.MethodPost, "/api/v1/devices/pairings", nil, cookie, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create pairing: %d %s", rec.Code, rec.Body.String())
	}
	offer := decodeBody[pairingResp](t, rec.Body.Bytes())
	if len(offer.Code) != 9 || offer.Code[4] != '-' || len(offer.Secret) < 32 {
		t.Fatalf("unexpected pairing offer: %+v", offer)
	}

	// Redeem via short code (lowercase, no dash) with a biometric public key.
	key, pub := newDeviceKey(t)
	rec = doJSONReq(t, h, http.MethodPost, "/api/v1/devices/pair", map[string]string{
		"code": strings.ToLower(strings.ReplaceAll(offer.Code, "-", "")), "name": "Test iPhone", "platform": "iOS", "model": "iPhone", "public_key": pub,
	}, nil, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("redeem pairing: %d %s", rec.Code, rec.Body.String())
	}
	paired := decodeBody[pairResp](t, rec.Body.Bytes())
	if !strings.HasPrefix(paired.Token, "omrd_") || paired.Device.Platform != "ios" || !paired.Device.HasBiometricKey {
		t.Fatalf("unexpected pair response: %+v", paired)
	}
	if strings.Contains(rec.Body.String(), "token_hash") || strings.Contains(rec.Body.String(), pub) {
		t.Fatal("pair response must not leak token hash or public key")
	}

	// Single use: the QR secret of the same offer is now dead too.
	rec = doJSONReq(t, h, http.MethodPost, "/api/v1/devices/pair", map[string]string{"secret": offer.Secret, "name": "Replay"}, nil, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("replayed pairing must fail: %d", rec.Code)
	}

	// Pairing status is visible to the web UI.
	rec = doJSONReq(t, h, http.MethodGet, "/api/v1/devices/pairings/"+offer.ID, nil, cookie, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"paired"`) {
		t.Fatalf("pairing status: %d %s", rec.Code, rec.Body.String())
	}

	tok := paired.Token
	// Reads and device write scopes work without elevation.
	if rec := doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces/"+wsID+"/transactions", nil, nil, tok); rec.Code != http.StatusOK {
		t.Fatalf("device read: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/rules", map[string]any{"name": "x"}, nil, tok); rec.Code == http.StatusForbidden {
		t.Fatalf("device rule write must pass auth: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSONReq(t, h, http.MethodGet, "/api/v1/accounts", nil, nil, tok); rec.Code != http.StatusOK {
		t.Fatalf("device global accounts read: %d", rec.Code)
	}

	// Ordinary admin routes work like a browser session (the app is biometric-locked).
	rec = doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/persons", map[string]any{"name": "Alex"}, nil, tok)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("admin route from a paired device: %d %s", rec.Code, rec.Body.String())
	}
	// Critical routes require elevation.
	tokenBody := map[string]any{"name": "x", "scopes": []string{"read:*"}}
	rec = doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/tokens", tokenBody, nil, tok)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "elevation_required") {
		t.Fatalf("critical route without elevation: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces/"+wsID+"/export/backup.json", nil, nil, tok)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "elevation_required") {
		t.Fatalf("backup export without elevation: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSONReq(t, h, http.MethodPost, "/api/v1/tokens", map[string]any{"name": "x", "scopes": []string{"admin"}}, nil, tok)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "elevation_required") {
		t.Fatalf("token minting without elevation: %d %s", rec.Code, rec.Body.String())
	}
	// Sessions cannot elevate; devices cannot use MCP.
	if rec := doJSONReq(t, h, http.MethodPost, "/api/v1/devices/current/elevation/challenge", nil, cookie, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("session elevation challenge: %d", rec.Code)
	}
	if rec := doJSONReq(t, h, http.MethodPost, "/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, nil, tok); rec.Code != http.StatusUnauthorized {
		t.Fatalf("device token on MCP: %d", rec.Code)
	}

	// Elevation: a bad signature fails and burns the challenge.
	rec = doJSONReq(t, h, http.MethodPost, "/api/v1/devices/current/elevation/challenge", nil, nil, tok)
	ch := decodeBody[struct {
		Challenge string `json:"challenge"`
		Message   string `json:"message"`
	}](t, rec.Body.Bytes())
	otherKey, _ := newDeviceKey(t)
	rec = doJSONReq(t, h, http.MethodPost, "/api/v1/devices/current/elevation", map[string]string{"challenge": ch.Challenge, "signature": signElevation(t, otherKey, ch.Message)}, nil, tok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("wrong key elevation: %d", rec.Code)
	}
	rec = doJSONReq(t, h, http.MethodPost, "/api/v1/devices/current/elevation", map[string]string{"challenge": ch.Challenge, "signature": signElevation(t, key, ch.Message)}, nil, tok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("burned challenge must not be reusable: %d", rec.Code)
	}

	rec = doJSONReq(t, h, http.MethodPost, "/api/v1/devices/current/elevation/challenge", nil, nil, tok)
	ch = decodeBody[struct {
		Challenge string `json:"challenge"`
		Message   string `json:"message"`
	}](t, rec.Body.Bytes())
	if ch.Message != string(auth.ElevationMessage(paired.Device.ID, ch.Challenge)) {
		t.Fatalf("unexpected elevation message %q", ch.Message)
	}
	rec = doJSONReq(t, h, http.MethodPost, "/api/v1/devices/current/elevation", map[string]string{"challenge": ch.Challenge, "signature": signElevation(t, key, ch.Message)}, nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("elevation: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/tokens", tokenBody, nil, tok)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("critical route while elevated: %d %s", rec.Code, rec.Body.String())
	}

	// Dropping elevation closes the window again.
	if rec := doJSONReq(t, h, http.MethodDelete, "/api/v1/devices/current/elevation", nil, nil, tok); rec.Code != http.StatusOK {
		t.Fatalf("drop elevation: %d", rec.Code)
	}
	if rec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/tokens", tokenBody, nil, tok); rec.Code != http.StatusForbidden {
		t.Fatalf("critical route after drop: %d", rec.Code)
	}

	// Devices list / rename from the web session.
	rec = doJSONReq(t, h, http.MethodGet, "/api/v1/devices", nil, cookie, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Test iPhone") {
		t.Fatalf("list devices: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSONReq(t, h, http.MethodPatch, "/api/v1/devices/"+paired.Device.ID, map[string]string{"name": "Work iPhone"}, cookie, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Work iPhone") {
		t.Fatalf("rename device: %d %s", rec.Code, rec.Body.String())
	}

	// Another user can neither see nor revoke the device.
	_, otherCookie := registerAndLogin(t, h, "other@example.test", "correct-horse-battery", "Other")
	if rec := doJSONReq(t, h, http.MethodDelete, "/api/v1/devices/"+paired.Device.ID, nil, otherCookie, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-user revoke: %d", rec.Code)
	}
	if rec := doJSONReq(t, h, http.MethodGet, "/api/v1/devices", nil, otherCookie, ""); strings.Contains(rec.Body.String(), paired.Device.ID) {
		t.Fatal("cross-user device listing leak")
	}

	// Revoke from the web; the token dies immediately.
	if rec := doJSONReq(t, h, http.MethodDelete, "/api/v1/devices/"+paired.Device.ID, nil, cookie, ""); rec.Code != http.StatusOK {
		t.Fatalf("revoke: %d", rec.Code)
	}
	if rec := doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces/"+wsID+"/transactions", nil, nil, tok); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token still works: %d", rec.Code)
	}

	// Audit trail covers the lifecycle.
	rec = doJSONReq(t, h, http.MethodGet, "/api/v1/audit-events", nil, cookie, "")
	for _, action := range []string{"device.pairing_created", "device.paired", "device.elevation_failed", "device.elevated", "admin.action", "device.renamed", "device.revoked"} {
		if !strings.Contains(rec.Body.String(), `"`+action+`"`) {
			t.Fatalf("audit log missing %s: %s", action, rec.Body.String())
		}
	}
}

func TestDevicePairingValidationAndSelfRevoke(t *testing.T) {
	srv, _ := newTestAPIServer(t)
	h := srv.Handler()
	_, cookie := registerAndLogin(t, h, "owner@example.test", "correct-horse-battery", "Personal")

	newOffer := func() pairingResp {
		rec := doJSONReq(t, h, http.MethodPost, "/api/v1/devices/pairings", nil, cookie, "")
		return decodeBody[pairingResp](t, rec.Body.Bytes())
	}
	offer := newOffer()
	// Invalid public key and missing name are rejected without consuming the offer.
	if rec := doJSONReq(t, h, http.MethodPost, "/api/v1/devices/pair", map[string]string{"secret": offer.Secret, "name": "P", "public_key": "bm90LWEta2V5"}, nil, ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid public key: %d", rec.Code)
	}
	if rec := doJSONReq(t, h, http.MethodPost, "/api/v1/devices/pair", map[string]string{"secret": offer.Secret}, nil, ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing name: %d", rec.Code)
	}
	if rec := doJSONReq(t, h, http.MethodPost, "/api/v1/devices/pair", map[string]string{"code": "ZZZZ-ZZZZ", "name": "P"}, nil, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong code: %d", rec.Code)
	}

	// A device without a biometric key can read but never elevate.
	rec := doJSONReq(t, h, http.MethodPost, "/api/v1/devices/pair", map[string]string{"secret": offer.Secret, "name": "Tablet", "platform": "android"}, nil, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("pair without key: %d %s", rec.Code, rec.Body.String())
	}
	paired := decodeBody[pairResp](t, rec.Body.Bytes())
	if rec := doJSONReq(t, h, http.MethodPost, "/api/v1/devices/current/elevation/challenge", nil, nil, paired.Token); rec.Code != http.StatusConflict {
		t.Fatalf("challenge without key: %d", rec.Code)
	}
	// Devices cannot create new pairings without elevation, but may unpair themselves.
	if rec := doJSONReq(t, h, http.MethodPost, "/api/v1/devices/pairings", nil, nil, paired.Token); rec.Code != http.StatusForbidden {
		t.Fatalf("device pairing creation without elevation: %d", rec.Code)
	}
	if rec := doJSONReq(t, h, http.MethodDelete, "/api/v1/devices/"+paired.Device.ID, nil, nil, paired.Token); rec.Code != http.StatusOK {
		t.Fatalf("self revoke: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSONReq(t, h, http.MethodGet, "/api/v1/devices", nil, nil, paired.Token); rec.Code != http.StatusUnauthorized {
		t.Fatalf("self-revoked token still valid: %d", rec.Code)
	}
}

// A phone paired before a fingerprint was set up gets its key later, but not with the device token alone.
func TestRegisterDeviceKeyLater(t *testing.T) {
	srv, _ := newTestAPIServer(t)
	h := srv.Handler()
	_, cookie := registerAndLogin(t, h, "owner@example.test", "correct-horse-battery", "Personal")
	offer := decodeBody[pairingResp](t, doJSONReq(t, h, http.MethodPost, "/api/v1/devices/pairings", nil, cookie, "").Body.Bytes())
	paired := decodeBody[pairResp](t, doJSONReq(t, h, http.MethodPost, "/api/v1/devices/pair", map[string]string{"secret": offer.Secret, "name": "Phone"}, nil, "").Body.Bytes())
	if paired.Device.HasBiometricKey {
		t.Fatal("paired without a key")
	}
	key, pub := newDeviceKey(t)
	put := func(pub, password string, cookie *http.Cookie, tok string) int {
		return doJSONReq(t, h, http.MethodPut, "/api/v1/devices/current/key", map[string]string{"public_key": pub, "password": password}, cookie, tok).Code
	}
	if c := put(pub, "wrong", nil, paired.Token); c != http.StatusForbidden {
		t.Fatalf("wrong password: %d", c)
	}
	if c := put("nonsense", "correct-horse-battery", nil, paired.Token); c != http.StatusBadRequest {
		t.Fatalf("invalid key: %d", c)
	}
	if c := put(pub, "correct-horse-battery", cookie, ""); c != http.StatusForbidden {
		t.Fatalf("browser session: %d", c)
	}
	challenge := func() *httptest.ResponseRecorder {
		return doJSONReq(t, h, http.MethodPost, "/api/v1/devices/current/elevation/challenge", nil, nil, paired.Token)
	}
	if rec := challenge(); rec.Code != http.StatusConflict {
		t.Fatalf("refused keys must not be stored: %d", rec.Code)
	}
	if c := put(pub, "correct-horse-battery", nil, paired.Token); c != http.StatusOK {
		t.Fatalf("register key: %d", c)
	}
	elevate := func(k *ecdsa.PrivateKey) int {
		ch := decodeBody[struct{ Challenge, Message string }](t, challenge().Body.Bytes())
		return doJSONReq(t, h, http.MethodPost, "/api/v1/devices/current/elevation", map[string]string{"challenge": ch.Challenge, "signature": signElevation(t, k, ch.Message)}, nil, paired.Token).Code
	}
	if c := elevate(key); c != http.StatusOK {
		t.Fatalf("elevate with the new key: %d", c)
	}
	// Replacing the key ends the elevation and the old key.
	key2, pub2 := newDeviceKey(t)
	if c := put(pub2, "correct-horse-battery", nil, paired.Token); c != http.StatusOK {
		t.Fatalf("replace key: %d", c)
	}
	if rec := doJSONReq(t, h, http.MethodPost, "/api/v1/devices/pairings", nil, nil, paired.Token); rec.Code != http.StatusForbidden {
		t.Fatalf("elevation survived the new key: %d", rec.Code)
	}
	if c := elevate(key); c != http.StatusForbidden {
		t.Fatalf("old key still works: %d", c)
	}
	if c := elevate(key2); c != http.StatusOK {
		t.Fatalf("elevate with the replaced key: %d", c)
	}
}
