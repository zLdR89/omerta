package auth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/store"
)

const (
	oidcFlowTTL = 10 * time.Minute
	oidcFlowAAD = "oidc-flow"
)

var (
	// ErrOIDCNotConnected means the provider knows the person, but no Omerta user is connected.
	ErrOIDCNotConnected = errors.New("this sign-in is not connected to an Omerta user")
	// ErrOIDCFlow covers an expired, foreign or manipulated sign-in attempt.
	ErrOIDCFlow = errors.New("the sign-in expired, please try again")
	// ErrOIDCTaken means the identity or the user already has another connection.
	ErrOIDCTaken = errors.New("this sign-in is already connected")
	// ErrOIDCOnlySignIn refuses to remove the last way to sign in.
	ErrOIDCOnlySignIn = errors.New("set a password first, otherwise you could not sign in any more")
)

// OIDCConfig describes the identity provider of the server's operator.
type OIDCConfig struct {
	Issuer, ClientID, ClientSecret string
	RedirectURL                    string
	AutoRegister                   bool // create a user for an unknown identity
}

// OIDC signs users in with an OpenID Connect provider (authorization code flow with PKCE).
type OIDC struct {
	cfg    OIDCConfig
	svc    *Service
	vault  *crypto.Vault
	client *http.Client

	mu       sync.Mutex
	provider *oidc.Provider
}

// oidcFlow travels in an encrypted cookie from the start to the callback.
type oidcFlow struct {
	State    string    `json:"s"`
	Nonce    string    `json:"n"`
	Verifier string    `json:"v"`
	LinkUser string    `json:"u,omitempty"` // connect this signed-in user instead of signing in
	Expires  time.Time `json:"e"`
}

// NewOIDC checks the settings; the provider is contacted at the first sign-in, so Omerta starts
// without it.
func NewOIDC(cfg OIDCConfig, svc *Service, vault *crypto.Vault) (*OIDC, error) {
	u, err := url.Parse(cfg.Issuer)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("issuer %q is not an address", cfg.Issuer)
	}
	ip := net.ParseIP(u.Hostname())
	if u.Scheme != "https" && (u.Scheme != "http" || (u.Hostname() != "localhost" && !ip.IsLoopback())) {
		return nil, fmt.Errorf("issuer %q must use https", cfg.Issuer)
	}
	if cfg.ClientID == "" {
		return nil, errors.New("client id is missing")
	}
	return &OIDC{cfg: cfg, svc: svc, vault: vault, client: &http.Client{Timeout: 10 * time.Second}}, nil
}

// Issuer identifies the provider in stored connections.
func (o *OIDC) Issuer() string { return o.cfg.Issuer }

func (o *OIDC) discover(ctx context.Context) (*oidc.Provider, *oauth2.Config, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.provider == nil {
		// The provider keeps this context for later key requests, so it must outlive the request.
		p, err := oidc.NewProvider(oidc.ClientContext(context.WithoutCancel(ctx), o.client), o.cfg.Issuer)
		if err != nil {
			return nil, nil, fmt.Errorf("reach the identity provider: %w", err)
		}
		o.provider = p
	}
	return o.provider, &oauth2.Config{
		ClientID: o.cfg.ClientID, ClientSecret: o.cfg.ClientSecret, RedirectURL: o.cfg.RedirectURL,
		Endpoint: o.provider.Endpoint(), Scopes: []string{oidc.ScopeOpenID, "email", "profile"},
	}, nil
}

// Start returns the provider's address and the sealed flow for the browser's cookie.
func (o *OIDC) Start(ctx context.Context, linkUser string) (address, sealed string, err error) {
	_, conf, err := o.discover(ctx)
	if err != nil {
		return "", "", err
	}
	f := oidcFlow{Verifier: oauth2.GenerateVerifier(), LinkUser: linkUser, Expires: time.Now().UTC().Add(oidcFlowTTL)}
	if f.State, err = generateRandomToken(32); err != nil {
		return "", "", err
	}
	if f.Nonce, err = generateRandomToken(32); err != nil {
		return "", "", err
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return "", "", err
	}
	if sealed, err = o.vault.EncryptString(string(raw), oidcFlowAAD); err != nil {
		return "", "", err
	}
	return conf.AuthCodeURL(f.State, oidc.Nonce(f.Nonce), oauth2.S256ChallengeOption(f.Verifier)), sealed, nil
}

// Finish handles the provider's answer. sessionUser is the signed-in user of the browser, if any.
// linked tells a new connection from a sign-in.
func (o *OIDC) Finish(ctx context.Context, sealed, state, code, sessionUser string) (u *domain.User, linked bool, err error) {
	raw, err := o.vault.DecryptString(sealed, oidcFlowAAD)
	if err != nil {
		return nil, false, ErrOIDCFlow
	}
	var f oidcFlow
	if json.Unmarshal([]byte(raw), &f) != nil || time.Now().UTC().After(f.Expires) ||
		subtle.ConstantTimeCompare([]byte(f.State), []byte(state)) != 1 || code == "" {
		return nil, false, ErrOIDCFlow
	}
	if f.LinkUser != "" && f.LinkUser != sessionUser {
		return nil, false, ErrOIDCFlow
	}
	provider, conf, err := o.discover(ctx)
	if err != nil {
		return nil, false, err
	}
	tok, err := conf.Exchange(oidc.ClientContext(ctx, o.client), code, oauth2.VerifierOption(f.Verifier))
	if err != nil {
		return nil, false, fmt.Errorf("exchange the code: %w", err)
	}
	rawID, _ := tok.Extra("id_token").(string)
	id, err := provider.Verifier(&oidc.Config{ClientID: o.cfg.ClientID}).Verify(ctx, rawID)
	if err != nil {
		return nil, false, fmt.Errorf("verify the id token: %w", err)
	}
	if id.Subject == "" || subtle.ConstantTimeCompare([]byte(id.Nonce), []byte(f.Nonce)) != 1 {
		return nil, false, ErrOIDCFlow
	}
	if f.LinkUser != "" {
		u, err = o.link(ctx, f.LinkUser, id.Subject)
		return u, true, err
	}
	u, err = o.svc.store.UserByIdentity(ctx, o.cfg.Issuer, id.Subject)
	if errors.Is(err, store.ErrNotFound) {
		if !o.cfg.AutoRegister {
			return nil, false, ErrOIDCNotConnected
		}
		u, err = o.register(ctx, id)
	}
	if err != nil {
		return nil, false, err
	}
	if u.DisabledAt != nil {
		return nil, false, ErrUserDisabled
	}
	return u, false, nil
}

func (o *OIDC) link(ctx context.Context, userID, subject string) (*domain.User, error) {
	u, err := o.svc.store.UserByIdentity(ctx, o.cfg.Issuer, subject)
	if err == nil {
		if u.ID == userID {
			return u, nil
		}
		return nil, ErrOIDCTaken
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	if has, err := o.svc.store.HasIdentity(ctx, userID, o.cfg.Issuer); err != nil || has {
		return nil, errors.Join(err, ErrOIDCTaken)
	}
	if err := o.svc.store.AddIdentity(ctx, o.cfg.Issuer, subject, userID); err != nil {
		return nil, err
	}
	return o.svc.store.GetUserByID(ctx, userID)
}

// register creates a user without a password. A known e-mail address is refused, never taken
// over: whoever controls the provider could otherwise become any user.
func (o *OIDC) register(ctx context.Context, id *oidc.IDToken) (*domain.User, error) {
	var claims struct {
		Email    string `json:"email"`
		Verified *bool  `json:"email_verified"`
		Name     string `json:"name"`
	}
	if err := id.Claims(&claims); err != nil {
		return nil, err
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	if !strings.Contains(email, "@") || (claims.Verified != nil && !*claims.Verified) {
		return nil, inputError("the identity provider sent no verified email address")
	}
	s := o.svc
	s.registerMu.Lock()
	defer s.registerMu.Unlock()
	// The first user becomes the admin and is always created at the server itself.
	if n, err := s.store.CountUsers(ctx); err != nil || n == 0 {
		return nil, errors.Join(err, ErrOIDCNotConnected)
	}
	if _, err := s.store.GetUserByEmail(ctx, email); err == nil {
		return nil, ErrOIDCNotConnected
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	name, err := NormalizeDisplayName(claims.Name)
	if err != nil {
		name = ""
	}
	u := &domain.User{Email: email, Role: "user", DisplayName: name}
	if err := s.store.CreateUserWithIdentity(ctx, u, o.cfg.Issuer, id.Subject); err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	ws := &domain.Workspace{Name: "Personal", Kind: "personal", DefaultCurrency: "EUR"}
	if err := s.store.CreateWorkspace(ctx, ws, u.ID); err != nil {
		return nil, fmt.Errorf("create default workspace: %w", err)
	}
	_ = s.store.SeedDefaultCategories(ctx, ws.ID)
	return u, nil
}

// ConfirmPassword checks the user's password before a new way to sign in is added.
func (s *Service) ConfirmPassword(ctx context.Context, email, password string) error {
	_, err := s.verifyCredentials(ctx, email, password)
	return err
}

// Status tells whether the user is connected and could sign in without the provider.
func (o *OIDC) Status(ctx context.Context, userID string) (connected, hasPassword bool, err error) {
	u, err := o.svc.store.GetUserByID(ctx, userID)
	if err != nil {
		return false, false, err
	}
	connected, err = o.svc.store.HasIdentity(ctx, userID, o.cfg.Issuer)
	return connected, u.PasswordHash != "", err
}

// Disconnect removes the connection unless it is the only way to sign in.
func (o *OIDC) Disconnect(ctx context.Context, userID string) error {
	_, hasPassword, err := o.Status(ctx, userID)
	if err != nil {
		return err
	}
	if !hasPassword {
		return ErrOIDCOnlySignIn
	}
	return o.svc.store.DeleteIdentity(ctx, userID, o.cfg.Issuer)
}
