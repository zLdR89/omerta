package auth

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"testing"
)

func TestNormalizePairingCode(t *testing.T) {
	cases := map[string]string{
		"ABCD-EFGH":  "ABCDEFGH",
		"abcd efgh":  "ABCDEFGH",
		"0O1I-L234":  "00111234",
		"ABCD-EFG":   "",
		"ABCD-EFGU":  "",
		"ABCD-EFGH9": "",
	}
	for in, want := range cases {
		if got := normalizePairingCode(in); got != want {
			t.Errorf("normalizePairingCode(%q) = %q, want %q", in, got, want)
		}
	}
	for i := 0; i < 50; i++ {
		code, err := randomPairingCode()
		if err != nil || normalizePairingCode(code) != code {
			t.Fatalf("random code %q not canonical: %v", code, err)
		}
	}
	if pairingLookupHash("short") != "" {
		t.Fatal("short non-code input must not produce a lookup hash")
	}
}

func TestVerifyDeviceSignatureFormats(t *testing.T) {
	msg := ElevationMessage("dev-1", "challenge")
	digest := sha256.Sum256(msg)

	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := ecdsa.SignASN1(rand.Reader, ec, digest[:])
	if err := VerifyDeviceSignature(&ec.PublicKey, msg, der); err != nil {
		t.Fatalf("DER ECDSA: %v", err)
	}
	r, s, _ := ecdsa.Sign(rand.Reader, ec, digest[:])
	raw := make([]byte, 64)
	r.FillBytes(raw[:32])
	s.FillBytes(raw[32:])
	if err := VerifyDeviceSignature(&ec.PublicKey, msg, raw); err != nil {
		t.Fatalf("P1363 ECDSA: %v", err)
	}
	if err := VerifyDeviceSignature(&ec.PublicKey, []byte("other"), der); err == nil {
		t.Fatal("signature over other message accepted")
	}

	rk, _ := rsa.GenerateKey(rand.Reader, 2048)
	rsig, _ := rsa.SignPKCS1v15(rand.Reader, rk, crypto.SHA256, digest[:])
	if err := VerifyDeviceSignature(&rk.PublicKey, msg, rsig); err != nil {
		t.Fatalf("RSA: %v", err)
	}

	// Key validation: P-384 and small RSA keys are rejected.
	p384, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	b, _ := x509.MarshalPKIXPublicKey(&p384.PublicKey)
	if _, err := parseDevicePublicKey(base64.StdEncoding.EncodeToString(b)); err == nil {
		t.Fatal("P-384 key accepted")
	}
	small, _ := rsa.GenerateKey(rand.Reader, 1024)
	b, _ = x509.MarshalPKIXPublicKey(&small.PublicKey)
	if _, err := parseDevicePublicKey(base64.StdEncoding.EncodeToString(b)); err == nil {
		t.Fatal("1024-bit RSA key accepted")
	}
	b, _ = x509.MarshalPKIXPublicKey(&ec.PublicKey)
	if _, err := parseDevicePublicKey(base64.RawURLEncoding.EncodeToString(b)); err != nil {
		t.Fatalf("base64url P-256 key rejected: %v", err)
	}
}
