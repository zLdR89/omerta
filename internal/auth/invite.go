package auth

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/store"
)

const (
	// InviteTTL is the lifetime of workspace, share and server invites.
	InviteTTL = 7 * 24 * time.Hour
	// PasswordResetTTL is the lifetime of a reset link.
	PasswordResetTTL = 24 * time.Hour

	maxDisplayNameLength = 40
)

// InviteOffer is returned once to whoever creates an invite; only the secret's hash is stored.
type InviteOffer struct {
	Invite *domain.Invite
	Secret string
}

// InviteInfo is what the holder of an invite learns before accepting it. It never contains
// an email address, and a share does not reveal the name of the workspace it comes from.
type InviteInfo struct {
	Kind          string    `json:"kind"`
	WorkspaceName string    `json:"workspace_name,omitempty"`
	InvitedBy     string    `json:"invited_by"`
	Role          string    `json:"role,omitempty"`
	Access        string    `json:"access,omitempty"`
	AccountCount  int       `json:"account_count,omitempty"`
	ExpiresAt     time.Time `json:"expires_at"`
}

// NewAccount is the data a new user registers with.
type NewAccount struct {
	Email           string
	Password        string
	DisplayName     string
	WorkspaceName   string
	DefaultCurrency string
}

type invalidInput struct{ msg string }

func (e invalidInput) Error() string        { return e.msg }
func (e invalidInput) Is(target error) bool { return target == ErrInvalidInput }

func inputError(format string, args ...any) error {
	return invalidInput{fmt.Sprintf(format, args...)}
}

func inviteSecretHash(secret string) string {
	return HashToken("invite:" + strings.TrimSpace(secret))
}

// InviteKey identifies an invite for rate limiting without keeping its secret.
func InviteKey(secret string) string { return inviteSecretHash(secret) }

// NormalizeDisplayName trims a display name and checks its length ("" is allowed).
func NormalizeDisplayName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if utf8.RuneCountInString(name) > maxDisplayNameLength {
		return "", inputError("display_name must be at most %d characters", maxDisplayNameLength)
	}
	return name, nil
}

// CreateInvite stores inv with a fresh secret and returns that secret once.
func (s *Service) CreateInvite(ctx context.Context, inv *domain.Invite) (*InviteOffer, error) {
	secret, err := generateRandomToken(32)
	if err != nil {
		return nil, err
	}
	ttl := InviteTTL
	if inv.Kind == domain.InvitePasswordReset {
		ttl = PasswordResetTTL
	}
	inv.SecretHash = inviteSecretHash(secret)
	inv.CreatedAt = time.Now().UTC()
	inv.ExpiresAt = inv.CreatedAt.Add(ttl)
	if err := s.store.CreateInvite(ctx, inv); err != nil {
		return nil, err
	}
	return &InviteOffer{Invite: inv, Secret: secret}, nil
}

// LookupInvite describes a usable invite, or fails with store.ErrInviteInvalid.
func (s *Service) LookupInvite(ctx context.Context, secret string) (*InviteInfo, error) {
	inv, err := s.store.OpenInvite(ctx, inviteSecretHash(secret), time.Now().UTC())
	if err != nil {
		return nil, err
	}
	info := &InviteInfo{Kind: inv.Kind, ExpiresAt: inv.ExpiresAt, Role: inv.Role, Access: inv.Access, AccountCount: len(inv.AccountIDs)}
	if maker, err := s.store.GetUserByID(ctx, inv.CreatedBy); err == nil {
		info.InvitedBy = maker.Name()
	}
	if inv.Kind == domain.InviteWorkspace {
		ws, err := s.store.GetWorkspace(ctx, *inv.WorkspaceID)
		if err != nil {
			return nil, err
		}
		info.WorkspaceName = ws.Name
	}
	return info, nil
}

// AcceptInvite redeems an invite for the signed-in user, or registers acct when userID is empty.
func (s *Service) AcceptInvite(ctx context.Context, secret, userID string, acct NewAccount) (*domain.Invite, *domain.User, error) {
	return s.redeem(ctx, secret, userID, acct, nil)
}

// PairInvite redeems an invite from the app in one step: it signs in an existing user or
// registers a new one, joins, and pairs the device. The raw device token is returned once.
func (s *Service) PairInvite(ctx context.Context, secret string, acct NewAccount, register bool, reg DeviceRegistration) (*domain.Invite, *domain.Device, string, error) {
	dev, raw, err := newDevice(reg)
	if err != nil {
		return nil, nil, "", err
	}
	if _, err := s.store.OpenInvite(ctx, inviteSecretHash(secret), time.Now().UTC()); err != nil {
		return nil, nil, "", err
	}
	userID := ""
	if !register {
		u, err := s.verifyCredentials(ctx, acct.Email, acct.Password)
		if err != nil {
			return nil, nil, "", err
		}
		userID = u.ID
	}
	inv, _, err := s.redeem(ctx, secret, userID, acct, dev)
	if err != nil {
		return nil, nil, "", err
	}
	return inv, dev, raw, nil
}

func (s *Service) redeem(ctx context.Context, secret, userID string, acct NewAccount, dev *domain.Device) (*domain.Invite, *domain.User, error) {
	r := store.Redemption{SecretHash: inviteSecretHash(secret), Now: time.Now().UTC(), UserID: userID, Device: dev}
	if userID == "" {
		// Check the invite first: only its holder may learn whether an email is taken, and
		// only then is the password worth hashing.
		inv, err := s.store.OpenInvite(ctx, r.SecretHash, r.Now)
		if err != nil {
			return nil, nil, err
		}
		if inv.Kind == domain.InvitePasswordReset {
			return nil, nil, store.ErrInviteInvalid
		}
		if r.NewUser, r.NewWorkspace, err = s.prepareAccount(ctx, acct); err != nil {
			return nil, nil, err
		}
	}
	inv, err := s.store.RedeemInvite(ctx, r)
	if err != nil {
		if r.NewUser != nil {
			if _, e := s.store.GetUserByEmail(ctx, r.NewUser.Email); e == nil {
				return nil, nil, ErrEmailExists // lost a race for the same address
			}
		}
		return nil, nil, err
	}
	if r.NewUser != nil {
		_ = s.store.SeedDefaultCategories(ctx, r.NewWorkspace.ID)
		return inv, r.NewUser, nil
	}
	u, err := s.store.GetUserByID(ctx, userID)
	return inv, u, err
}

// prepareAccount validates registration data and builds the user and their private workspace.
func (s *Service) prepareAccount(ctx context.Context, a NewAccount) (*domain.User, *domain.Workspace, error) {
	email := strings.ToLower(strings.TrimSpace(a.Email))
	if email == "" || !strings.Contains(email, "@") {
		return nil, nil, inputError("valid email is required")
	}
	name, err := NormalizeDisplayName(a.DisplayName)
	if err != nil {
		return nil, nil, err
	}
	cur := "EUR"
	if strings.TrimSpace(a.DefaultCurrency) != "" {
		if cur, err = domain.NormalizeCurrency(a.DefaultCurrency); err != nil {
			return nil, nil, inputError("%s", err.Error())
		}
	}
	if _, err := s.store.GetUserByEmail(ctx, email); err == nil {
		return nil, nil, ErrEmailExists
	}
	hash, err := HashPassword(a.Password)
	if err != nil {
		return nil, nil, err
	}
	wsName := strings.TrimSpace(a.WorkspaceName)
	if wsName == "" {
		wsName = "Personal"
	}
	return &domain.User{Email: email, PasswordHash: hash, Role: "user", DisplayName: name},
		&domain.Workspace{Name: wsName, Kind: "personal", DefaultCurrency: cur}, nil
}

// ChangePassword sets a new password after checking the current one. Every session except
// the one with rawSessionToken ends.
func (s *Service) ChangePassword(ctx context.Context, email, current, next, rawSessionToken string) error {
	u, err := s.verifyCredentials(ctx, email, current)
	if err != nil {
		return err
	}
	hash, err := HashPassword(next)
	if err != nil {
		return err
	}
	keep := ""
	if rawSessionToken != "" {
		keep = HashToken(rawSessionToken)
	}
	return s.store.SetPassword(ctx, u.ID, hash, keep)
}

// ResetPassword uses a reset link. It ends every session of the user.
func (s *Service) ResetPassword(ctx context.Context, secret, next string) (*domain.User, error) {
	now := time.Now().UTC()
	h := inviteSecretHash(secret)
	inv, err := s.store.OpenInvite(ctx, h, now)
	if err != nil {
		return nil, err
	}
	if inv.Kind != domain.InvitePasswordReset {
		return nil, store.ErrInviteInvalid
	}
	hash, err := HashPassword(next)
	if err != nil {
		return nil, err
	}
	u, err := s.store.RedeemPasswordReset(ctx, h, hash, now)
	if err != nil {
		return nil, err
	}
	s.throttle.succeed(u.Email)
	return u, nil
}
