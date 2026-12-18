package crypto

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func randomKey(t *testing.T) []byte {
	t.Helper()
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	return k
}

func TestVaultRoundTripAndTamperDetection(t *testing.T) {
	v1, err := NewVault(randomKey(t))
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}

	secret := "synthetic-oauth-session-payload"
	aad := "workspace:ws-1:connection:conn-1"

	ct1, err := v1.EncryptString(secret, aad)
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}
	ct2, err := v1.EncryptString(secret, aad)
	if err != nil {
		t.Fatalf("EncryptString 2: %v", err)
	}
	if ct1 == ct2 {
		t.Fatal("expected distinct ciphertexts due to random nonces")
	}
	if strings.Contains(ct1, secret) {
		t.Fatal("ciphertext leaked plaintext")
	}

	got, err := v1.DecryptString(ct1, aad)
	if err != nil {
		t.Fatalf("DecryptString: %v", err)
	}
	if got != secret {
		t.Fatalf("got %q, want %q", got, secret)
	}

	// Wrong AAD must fail authentication.
	if _, err := v1.DecryptString(ct1, "workspace:ws-2:connection:conn-1"); err == nil {
		t.Fatal("expected decryption failure with wrong AAD")
	}

	// Wrong key must fail authentication.
	v2, err := NewVault(randomKey(t))
	if err != nil {
		t.Fatalf("NewVault v2: %v", err)
	}
	if _, err := v2.DecryptString(ct1, aad); err == nil {
		t.Fatal("expected decryption failure with wrong key")
	}

	// Tampered ciphertext must fail authentication.
	tampered := ct1[:len(ct1)-2] + "AA"
	if tampered == ct1 {
		tampered = ct1[:len(ct1)-2] + "BB"
	}
	if _, err := v1.DecryptString(tampered, aad); err == nil {
		t.Fatal("expected decryption failure on tampered ciphertext")
	}
}

func TestSecretStringRedaction(t *testing.T) {
	s := SecretString("super-secret-value")
	if fmt.Sprintf("%s", s) != "[REDACTED]" {
		t.Fatalf("String() leaked secret: %s", s)
	}
	if fmt.Sprintf("%#v", s) != "[REDACTED]" {
		t.Fatalf("GoString() leaked secret: %#v", s)
	}
	if s.LogValue().String() != "[REDACTED]" {
		t.Fatalf("LogValue() leaked secret: %s", s.LogValue().String())
	}
	b, err := json.Marshal(s)
	if err != nil || string(b) != `"[REDACTED]"` {
		t.Fatalf("MarshalJSON() leaked secret: %s err=%v", string(b), err)
	}
	if s.Reveal() != "super-secret-value" {
		t.Fatal("Reveal() did not return original value")
	}
}

func TestIBANHelpers(t *testing.T) {
	// Synthetic allowlisted test IBAN
	iban := "de89 3704 0044 0532 0130 00"
	masked := MaskIBAN(iban)
	if masked != "DE89 **** **** **** 3000" {
		t.Fatalf("unexpected masked IBAN: %q", masked)
	}

	v, err := NewVault(randomKey(t))
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	h1 := v.HashIBAN(iban)
	h2 := v.HashIBAN("DE89370400440532013000")
	if h1 == "" || h1 != h2 {
		t.Fatalf("expected deterministic normalized IBAN hash, got %q vs %q", h1, h2)
	}
}
