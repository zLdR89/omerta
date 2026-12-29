package auth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/store"
)

const (
	deviceTokenPrefix = "omrd_"

	// PairingTTL is the lifetime of a pairing offer (QR + short code).
	PairingTTL = 5 * time.Minute
	// ElevationTTL is how long a biometric-confirmed admin elevation stays valid.
	ElevationTTL = 5 * time.Minute
	// ChallengeTTL is how long an elevation challenge may be signed.
	ChallengeTTL = 2 * time.Minute

	// pairingCodeAlphabet is Crockford-style base32 without ambiguous characters (I, L, O, U).
	pairingCodeAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	pairingCodeLength   = 8
	maxDeviceNameLength = 64
)

var (
	ErrInvalidPublicKey = errors.New("public_key must be a base64 SubjectPublicKeyInfo of an ECDSA P-256 or RSA (>=2048 bit) key")
	ErrNoBiometricKey   = errors.New("device has no biometric key registered; re-pair the device to enable admin actions")
	ErrInvalidSignature = errors.New("invalid or expired elevation challenge signature")
)

// PairingOffer is returned once to the caller that creates a pairing; only hashes are stored.
type PairingOffer struct {
	Pairing *domain.DevicePairing
	Code    string // short code, formatted XXXX-XXXX
	Secret  string // high-entropy QR secret
}

// DeviceRegistration carries the client-supplied metadata for redeeming a pairing.
type DeviceRegistration struct {
	Name       string
	Platform   string
	Model      string
	AppVersion string
	PublicKey  string // optional base64 SPKI DER of a biometric-bound hardware key
}

// CreatePairing issues a single-use pairing offer valid for PairingTTL.
func (s *Service) CreatePairing(ctx context.Context, userID string) (*PairingOffer, error) {
	code, err := randomPairingCode()
	if err != nil {
		return nil, err
	}
	secret, err := generateRandomToken(32)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	p := &domain.DevicePairing{
		UserID:     userID,
		CodeHash:   pairingCodeHash(code),
		SecretHash: pairingSecretHash(secret),
		ExpiresAt:  now.Add(PairingTTL),
		CreatedAt:  now,
	}
	if err := s.store.CreateDevicePairing(ctx, p); err != nil {
		return nil, err
	}
	return &PairingOffer{Pairing: p, Code: code[:4] + "-" + code[4:], Secret: secret}, nil
}

// RedeemPairing exchanges a short code or QR secret for a new device and its raw bearer token
// (returned exactly once).
func (s *Service) RedeemPairing(ctx context.Context, codeOrSecret string, reg DeviceRegistration) (*domain.Device, string, error) {
	lookup := pairingLookupHash(codeOrSecret)
	if lookup == "" {
		return nil, "", store.ErrPairingInvalid
	}
	dev, raw, err := newDevice(reg)
	if err != nil {
		return nil, "", err
	}
	if _, err := s.store.RedeemDevicePairing(ctx, lookup, dev, time.Now().UTC()); err != nil {
		return nil, "", err
	}
	return dev, raw, nil
}

// newDevice validates the client's registration data and mints the raw device token.
func newDevice(reg DeviceRegistration) (*domain.Device, string, error) {
	name := strings.TrimSpace(reg.Name)
	if name == "" {
		return nil, "", inputError("device name is required")
	}
	if utf8.RuneCountInString(name) > maxDeviceNameLength {
		return nil, "", inputError("device name must be at most %d characters", maxDeviceNameLength)
	}
	pub := strings.TrimSpace(reg.PublicKey)
	if pub != "" {
		if _, err := parseDevicePublicKey(pub); err != nil {
			return nil, "", err
		}
	}
	randPart, err := generateRandomToken(32)
	if err != nil {
		return nil, "", err
	}
	raw := deviceTokenPrefix + randPart
	return &domain.Device{
		Name:        name,
		Platform:    normalizePlatform(reg.Platform),
		Model:       truncate(strings.TrimSpace(reg.Model), maxDeviceNameLength),
		AppVersion:  truncate(strings.TrimSpace(reg.AppVersion), 32),
		TokenHash:   HashToken(raw),
		TokenPrefix: raw[:12],
		PublicKey:   pub,
	}, raw, nil
}

func (s *Service) authenticateDeviceToken(ctx context.Context, rawToken string) (*Principal, error) {
	dev, err := s.store.GetDeviceByTokenHash(ctx, HashToken(rawToken))
	if err != nil {
		return nil, ErrUnauthorized
	}
	if dev.RevokedAt != nil {
		return nil, ErrTokenRevoked
	}
	u, err := s.store.GetUserByID(ctx, dev.UserID)
	if err != nil || u.DisabledAt != nil {
		return nil, ErrUnauthorized
	}
	_ = s.store.TouchDevice(ctx, dev.ID, time.Now().UTC())
	return &Principal{
		Kind:          "device",
		UserID:        u.ID,
		Email:         u.Email,
		UserRole:      u.Role,
		DisplayName:   u.DisplayName,
		AllWorkspaces: true,
		DeviceID:      dev.ID,
		Scopes:        append([]string(nil), DeviceScopes...),
		PIIMode:       "full",
		ElevatedUntil: dev.ElevatedUntil,
	}, nil
}

// RegisterDeviceKey adds or replaces the biometric key of a paired device. The device token alone
// must not be enough, or a stolen token could confirm critical actions with a key of its own.
func (s *Service) RegisterDeviceKey(ctx context.Context, p *Principal, publicKey, password string) (*domain.Device, error) {
	if p == nil || p.Kind != "device" {
		return nil, ErrForbidden
	}
	pub := strings.TrimSpace(publicKey)
	if _, err := parseDevicePublicKey(pub); err != nil {
		return nil, err
	}
	if err := s.ConfirmPassword(ctx, p.Email, password); err != nil {
		return nil, err
	}
	if err := s.store.SetDevicePublicKey(ctx, p.DeviceID, pub); err != nil {
		return nil, err
	}
	return s.store.GetDeviceForUser(ctx, p.UserID, p.DeviceID)
}

// CreateElevationChallenge issues a one-time challenge that the device must sign with its
// biometric-bound key. The raw challenge is returned once; only its hash is stored.
func (s *Service) CreateElevationChallenge(ctx context.Context, p *Principal) (string, time.Time, error) {
	if p == nil || p.Kind != "device" {
		return "", time.Time{}, ErrForbidden
	}
	dev, err := s.store.GetDeviceForUser(ctx, p.UserID, p.DeviceID)
	if err != nil || dev.RevokedAt != nil {
		return "", time.Time{}, ErrUnauthorized
	}
	if !dev.HasBiometricKey {
		return "", time.Time{}, ErrNoBiometricKey
	}
	challenge, err := generateRandomToken(32)
	if err != nil {
		return "", time.Time{}, err
	}
	exp := time.Now().UTC().Add(ChallengeTTL)
	if err := s.store.SetDeviceChallenge(ctx, dev.ID, HashToken(challenge), exp); err != nil {
		return "", time.Time{}, err
	}
	return challenge, exp, nil
}

// ElevationMessage is the exact byte string a device signs (SHA-256 with ECDSA or RSA PKCS#1 v1.5).
func ElevationMessage(deviceID, challenge string) []byte {
	return []byte("omerta-elevate:v1:" + deviceID + ":" + challenge)
}

// CompleteElevation verifies the signed challenge and grants an admin elevation for ElevationTTL.
func (s *Service) CompleteElevation(ctx context.Context, p *Principal, challenge, signatureB64 string) (time.Time, error) {
	if p == nil || p.Kind != "device" {
		return time.Time{}, ErrForbidden
	}
	dev, err := s.store.GetDeviceForUser(ctx, p.UserID, p.DeviceID)
	if err != nil || dev.RevokedAt != nil {
		return time.Time{}, ErrUnauthorized
	}
	if !dev.HasBiometricKey {
		return time.Time{}, ErrNoBiometricKey
	}
	now := time.Now().UTC()
	ok, err := s.store.ConsumeDeviceChallenge(ctx, dev.ID, HashToken(strings.TrimSpace(challenge)), now)
	if err != nil {
		return time.Time{}, err
	}
	if !ok {
		return time.Time{}, ErrInvalidSignature
	}
	sig, err := decodeBase64(signatureB64)
	if err != nil {
		return time.Time{}, ErrInvalidSignature
	}
	pub, err := parseDevicePublicKey(dev.PublicKey)
	if err != nil {
		return time.Time{}, ErrInvalidSignature
	}
	if err := VerifyDeviceSignature(pub, ElevationMessage(dev.ID, strings.TrimSpace(challenge)), sig); err != nil {
		return time.Time{}, ErrInvalidSignature
	}
	until := now.Add(ElevationTTL)
	if err := s.store.SetDeviceElevation(ctx, dev.ID, &until); err != nil {
		return time.Time{}, err
	}
	return until, nil
}

// DropElevation ends a device's elevation immediately.
func (s *Service) DropElevation(ctx context.Context, p *Principal) error {
	if p == nil || p.Kind != "device" {
		return ErrForbidden
	}
	return s.store.SetDeviceElevation(ctx, p.DeviceID, nil)
}

// VerifyDeviceSignature checks a SHA-256 signature (ASN.1 DER ECDSA or RSA PKCS#1 v1.5) over msg.
func VerifyDeviceSignature(pub crypto.PublicKey, msg, sig []byte) error {
	digest := sha256.Sum256(msg)
	switch k := pub.(type) {
	case *ecdsa.PublicKey:
		if ecdsa.VerifyASN1(k, digest[:], sig) {
			return nil
		}
		// Some secure elements return raw r||s (IEEE P1363) instead of DER.
		if len(sig) == 64 {
			r := new(big.Int).SetBytes(sig[:32])
			sv := new(big.Int).SetBytes(sig[32:])
			if ecdsa.Verify(k, digest[:], r, sv) {
				return nil
			}
		}
		return ErrInvalidSignature
	case *rsa.PublicKey:
		if err := rsa.VerifyPKCS1v15(k, crypto.SHA256, digest[:], sig); err != nil {
			return ErrInvalidSignature
		}
		return nil
	default:
		return ErrInvalidSignature
	}
}

func parseDevicePublicKey(b64 string) (crypto.PublicKey, error) {
	der, err := decodeBase64(b64)
	if err != nil || len(der) == 0 || len(der) > 4096 {
		return nil, ErrInvalidPublicKey
	}
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, ErrInvalidPublicKey
	}
	switch k := pub.(type) {
	case *ecdsa.PublicKey:
		if k.Curve != elliptic.P256() {
			return nil, ErrInvalidPublicKey
		}
	case *rsa.PublicKey:
		if k.N.BitLen() < 2048 {
			return nil, ErrInvalidPublicKey
		}
	default:
		return nil, ErrInvalidPublicKey
	}
	return pub, nil
}

func decodeBase64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil {
			return b, nil
		}
	}
	return nil, errors.New("invalid base64")
}

func randomPairingCode() (string, error) {
	b := make([]byte, pairingCodeLength)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("crypto/rand: %w", err)
	}
	out := make([]byte, pairingCodeLength)
	for i, v := range b {
		out[i] = pairingCodeAlphabet[int(v)%len(pairingCodeAlphabet)] // 256 % 32 == 0: unbiased
	}
	return string(out), nil
}

// normalizePairingCode uppercases, strips separators, and maps ambiguous characters; it returns
// "" when the input is not a well-formed short code.
func normalizePairingCode(in string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(in) {
		switch r {
		case '-', ' ', '\t':
			continue
		case 'O':
			r = '0'
		case 'I', 'L':
			r = '1'
		}
		if !strings.ContainsRune(pairingCodeAlphabet, r) {
			return ""
		}
		b.WriteRune(r)
	}
	if b.Len() != pairingCodeLength {
		return ""
	}
	return b.String()
}

func pairingCodeHash(code string) string     { return HashToken("pair-code:" + code) }
func pairingSecretHash(secret string) string { return HashToken("pair-secret:" + secret) }

func pairingLookupHash(codeOrSecret string) string {
	in := strings.TrimSpace(codeOrSecret)
	if in == "" {
		return ""
	}
	if code := normalizePairingCode(in); code != "" {
		return pairingCodeHash(code)
	}
	if len(in) < 32 {
		return ""
	}
	return pairingSecretHash(in)
}

func normalizePlatform(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "ios", "ipados":
		return "ios"
	case "android":
		return "android"
	default:
		return "other"
	}
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
