package enablebanking

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"time"
)

// GeneratedKeyPair holds a freshly generated RSA private key (PKCS#8 PEM) and
// self-signed X.509 certificate (PEM) ready for Enable Banking Control Panel registration.
type GeneratedKeyPair struct {
	PrivateKeyPEM  string
	CertificatePEM string
}

// GenerateRSAKeyPairAndCert generates a 4096-bit RSA private key (PKCS#8 PEM) and a
// self-signed X.509 PEM certificate valid for 365 days (compatible with Enable Banking's "Provide Key").
func GenerateRSAKeyPairAndCert(commonName string, bits int) (*GeneratedKeyPair, error) {
	if bits < 2048 {
		bits = 4096
	}
	if commonName == "" {
		commonName = "omerta-enable-banking"
	}

	priv, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		return nil, fmt.Errorf("generate RSA key: %w", err)
	}

	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return nil, fmt.Errorf("generate certificate serial: %w", err)
	}

	now := time.Now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   commonName,
			Organization: []string{"Omerta Self-Hosted"},
		},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.AddDate(0, 0, 365),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		BasicConstraintsValid: true,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return nil, fmt.Errorf("create self-signed X.509 certificate: %w", err)
	}

	pkcs8Bytes, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, fmt.Errorf("marshal PKCS#8 private key: %w", err)
	}

	privPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: pkcs8Bytes,
	})
	certPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: certDER,
	})

	return &GeneratedKeyPair{
		PrivateKeyPEM:  string(privPEM),
		CertificatePEM: string(certPEM),
	}, nil
}

// ParseRSAPrivateKey parses a PEM-encoded PKCS#1 or PKCS#8 RSA private key.
func ParseRSAPrivateKey(pemBytes []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("invalid PEM data: no block found")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse RSA private key: %w", err)
	}
	rsaKey, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("private key is not an RSA key")
	}
	return rsaKey, nil
}

// SignJWT creates an RS256 JWT required by Enable Banking API authentication.
// Header: {"typ":"JWT","alg":"RS256","kid":appID}
// Claims: {"iss":"enablebanking.com","aud":"api.enablebanking.com","iat":now,"exp":now+ttl}
func SignJWT(appID string, key *rsa.PrivateKey, now time.Time, ttl time.Duration) (string, error) {
	if appID == "" {
		return "", errors.New("enable banking application ID (kid) is required")
	}
	if key == nil {
		return "", errors.New("RSA private key is required")
	}
	if ttl <= 0 {
		ttl = time.Hour
	}

	header := map[string]string{
		"typ": "JWT",
		"alg": "RS256",
		"kid": appID,
	}
	claims := map[string]any{
		"iss": "enablebanking.com",
		"aud": "api.enablebanking.com",
		"iat": now.UTC().Unix(),
		"exp": now.UTC().Add(ttl).Unix(),
	}

	hdrJSON, err := json.Marshal(header)
	if err != nil {
		return "", err
	}
	clmJSON, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}

	signingInput := base64.RawURLEncoding.EncodeToString(hdrJSON) + "." + base64.RawURLEncoding.EncodeToString(clmJSON)
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("sign RS256 JWT: %w", err)
	}

	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}
