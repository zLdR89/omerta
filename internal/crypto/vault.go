package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
)

const ciphertextPrefix = "v1:"

// SecretString wraps sensitive strings so they are never accidentally logged or formatted.
type SecretString string

func (SecretString) String() string                 { return "[REDACTED]" }
func (SecretString) GoString() string               { return "[REDACTED]" }
func (SecretString) LogValue() slog.Value           { return slog.StringValue("[REDACTED]") }
func (s SecretString) MarshalJSON() ([]byte, error) { return []byte(`"[REDACTED]"`), nil }
func (s SecretString) Reveal() string               { return string(s) }

// Vault provides AES-256-GCM authenticated encryption at rest and keyed IBAN hashing.
type Vault struct {
	key []byte
	gcm cipher.AEAD
}

// NewVault constructs an AES-256-GCM vault from a 32-byte master key.
func NewVault(masterKey []byte) (*Vault, error) {
	if len(masterKey) != 32 {
		return nil, fmt.Errorf("vault requires a 32-byte AES-256 master key, got %d bytes", len(masterKey))
	}
	keyCopy := make([]byte, 32)
	copy(keyCopy, masterKey)

	block, err := aes.NewCipher(keyCopy)
	if err != nil {
		return nil, fmt.Errorf("aes.NewCipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("cipher.NewGCM: %w", err)
	}

	return &Vault{key: keyCopy, gcm: gcm}, nil
}

// EncryptString encrypts plaintext using AES-256-GCM with optional associated data (AAD)
// and returns a versioned base64 string ("v1:...").
func (v *Vault) EncryptString(plaintext string, aad string) (string, error) {
	if v == nil || v.gcm == nil {
		return "", errors.New("vault is not initialized")
	}
	nonce := make([]byte, v.gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	var aadBytes []byte
	if aad != "" {
		aadBytes = []byte(aad)
	}
	sealed := v.gcm.Seal(nonce, nonce, []byte(plaintext), aadBytes)
	return ciphertextPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptString decrypts a versioned AES-256-GCM ciphertext produced by EncryptString.
func (v *Vault) DecryptString(ciphertext string, aad string) (string, error) {
	if v == nil || v.gcm == nil {
		return "", errors.New("vault is not initialized")
	}
	if !strings.HasPrefix(ciphertext, ciphertextPrefix) {
		return "", errors.New("unsupported ciphertext format")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(ciphertext, ciphertextPrefix))
	if err != nil {
		return "", fmt.Errorf("decode ciphertext: %w", err)
	}
	nonceSize := v.gcm.NonceSize()
	if len(raw) < nonceSize+v.gcm.Overhead() {
		return "", errors.New("ciphertext too short")
	}
	nonce, body := raw[:nonceSize], raw[nonceSize:]
	var aadBytes []byte
	if aad != "" {
		aadBytes = []byte(aad)
	}
	plain, err := v.gcm.Open(nil, nonce, body, aadBytes)
	if err != nil {
		return "", errors.New("decrypt failed: authentication error")
	}
	return string(plain), nil
}

// HashIBAN returns a deterministic HMAC-SHA256 hex digest of a normalized IBAN.
// Returns empty string for empty input.
func (v *Vault) HashIBAN(iban string) string {
	norm := NormalizeIBAN(iban)
	if norm == "" {
		return ""
	}
	mac := hmac.New(sha256.New, v.key)
	mac.Write([]byte("iban:"))
	mac.Write([]byte(norm))
	return hex.EncodeToString(mac.Sum(nil))
}

// HashIdentity returns a deterministic HMAC-SHA256 hex digest for a non-IBAN account
// identifier such as an e-mail address ("email") or provider hash ("eb_hash").
// Returns empty string when value is empty.
func (v *Vault) HashIdentity(kind, value string) string {
	k := strings.ToLower(strings.TrimSpace(kind))
	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return ""
	}
	if k == "" {
		k = "other"
	}
	mac := hmac.New(sha256.New, v.key)
	mac.Write([]byte("id:"))
	mac.Write([]byte(k))
	mac.Write([]byte(":"))
	mac.Write([]byte(val))
	return hex.EncodeToString(mac.Sum(nil))
}

// HashIdentifier returns a keyed, non-reversible hash of an identifier that must not be
// stored in clear (an import's account label may be a full IBAN, card number or e-mail
// address). Case and surrounding space do not matter; kind separates unrelated uses.
func (v *Vault) HashIdentifier(kind, id string) string {
	norm := strings.ToLower(strings.TrimSpace(id))
	if norm == "" {
		return ""
	}
	mac := hmac.New(sha256.New, v.key)
	mac.Write([]byte(kind + ":"))
	mac.Write([]byte(norm))
	return hex.EncodeToString(mac.Sum(nil))
}

// NormalizeIBAN uppercases and removes whitespace/hyphens from an IBAN.
func NormalizeIBAN(iban string) string {
	s := strings.ToUpper(strings.TrimSpace(iban))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	return s
}

// MaskIBAN masks all middle characters of an IBAN, preserving only country/check prefix and last 4 chars.
// Example: "DE89370400440532013000" -> "DE89 **** **** **** 3000"
func MaskIBAN(iban string) string {
	norm := NormalizeIBAN(iban)
	if norm == "" {
		return ""
	}
	if len(norm) <= 8 {
		return strings.Repeat("*", len(norm))
	}
	prefix := norm[:4]
	suffix := norm[len(norm)-4:]
	return fmt.Sprintf("%s **** **** **** %s", prefix, suffix)
}
