package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

// runDeviceParitySuite exercises device pairing, device tokens, elevation challenges and the audit
// log on both SQLite and PostgreSQL (called from runRepositoryParitySuite).
func runDeviceParitySuite(t *testing.T, st *Store, userID string) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()

	pairing := &domain.DevicePairing{
		UserID:     userID,
		CodeHash:   "code-hash-1",
		SecretHash: "secret-hash-1",
		ExpiresAt:  now.Add(5 * time.Minute),
	}
	if err := st.CreateDevicePairing(ctx, pairing); err != nil {
		t.Fatalf("CreateDevicePairing: %v", err)
	}
	expired := &domain.DevicePairing{
		UserID:     userID,
		CodeHash:   "code-hash-expired",
		SecretHash: "secret-hash-expired",
		ExpiresAt:  now.Add(-time.Second),
	}
	if err := st.CreateDevicePairing(ctx, expired); err != nil {
		t.Fatalf("CreateDevicePairing expired: %v", err)
	}

	if _, err := st.RedeemDevicePairing(ctx, "code-hash-expired", &domain.Device{Name: "x", TokenHash: "th-x"}, now); !errors.Is(err, ErrPairingInvalid) {
		t.Fatalf("expired pairing must be rejected, got %v", err)
	}
	if _, err := st.RedeemDevicePairing(ctx, "unknown", &domain.Device{Name: "x", TokenHash: "th-y"}, now); !errors.Is(err, ErrPairingInvalid) {
		t.Fatalf("unknown pairing must be rejected, got %v", err)
	}

	dev := &domain.Device{Name: "Test Phone", Platform: "android", Model: "Pixel", TokenHash: "device-token-hash", TokenPrefix: "omrd_abc", PublicKey: "pk"}
	redeemed, err := st.RedeemDevicePairing(ctx, "secret-hash-1", dev, now)
	if err != nil {
		t.Fatalf("RedeemDevicePairing: %v", err)
	}
	if redeemed.DeviceID == nil || *redeemed.DeviceID != dev.ID || dev.UserID != userID {
		t.Fatalf("pairing not linked to device: %+v / %+v", redeemed, dev)
	}
	// Single use: neither the code nor the secret can be redeemed again.
	if _, err := st.RedeemDevicePairing(ctx, "code-hash-1", &domain.Device{Name: "y", TokenHash: "th-z"}, now); !errors.Is(err, ErrPairingInvalid) {
		t.Fatalf("pairing must be single use, got %v", err)
	}
	got, err := st.GetDevicePairing(ctx, userID, pairing.ID)
	if err != nil || got.UsedAt == nil || got.DeviceID == nil {
		t.Fatalf("GetDevicePairing: %+v err=%v", got, err)
	}

	byHash, err := st.GetDeviceByTokenHash(ctx, "device-token-hash")
	if err != nil || byHash.ID != dev.ID || !byHash.HasBiometricKey || byHash.Platform != "android" {
		t.Fatalf("GetDeviceByTokenHash: %+v err=%v", byHash, err)
	}
	if err := st.RenameDevice(ctx, userID, dev.ID, "Work Phone"); err != nil {
		t.Fatalf("RenameDevice: %v", err)
	}
	if err := st.RenameDevice(ctx, "other-user", dev.ID, "Stolen"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RenameDevice must be user-scoped, got %v", err)
	}
	if err := st.TouchDevice(ctx, dev.ID, now); err != nil {
		t.Fatalf("TouchDevice: %v", err)
	}

	// Challenge: wrong hash rejected, right hash consumed once, expired rejected.
	if err := st.SetDeviceChallenge(ctx, dev.ID, "ch-1", now.Add(time.Minute)); err != nil {
		t.Fatalf("SetDeviceChallenge: %v", err)
	}
	if ok, err := st.ConsumeDeviceChallenge(ctx, dev.ID, "ch-wrong", now); err != nil || ok {
		t.Fatalf("wrong challenge accepted: ok=%v err=%v", ok, err)
	}
	if ok, err := st.ConsumeDeviceChallenge(ctx, dev.ID, "ch-1", now); err != nil || !ok {
		t.Fatalf("valid challenge rejected: ok=%v err=%v", ok, err)
	}
	if ok, _ := st.ConsumeDeviceChallenge(ctx, dev.ID, "ch-1", now); ok {
		t.Fatal("challenge must be single use")
	}
	_ = st.SetDeviceChallenge(ctx, dev.ID, "ch-2", now.Add(-time.Second))
	if ok, _ := st.ConsumeDeviceChallenge(ctx, dev.ID, "ch-2", now); ok {
		t.Fatal("expired challenge must be rejected")
	}

	until := now.Add(5 * time.Minute)
	if err := st.SetDeviceElevation(ctx, dev.ID, &until); err != nil {
		t.Fatalf("SetDeviceElevation: %v", err)
	}
	list, err := st.ListDevicesForUser(ctx, userID)
	if err != nil || len(list) != 1 || list[0].Name != "Work Phone" || list[0].ElevatedUntil == nil || list[0].LastSeenAt == nil {
		t.Fatalf("ListDevicesForUser: %+v err=%v", list, err)
	}

	if err := st.RevokeDevice(ctx, userID, dev.ID, now); err != nil {
		t.Fatalf("RevokeDevice: %v", err)
	}
	if err := st.RevokeDevice(ctx, userID, dev.ID, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("double revoke must report not found, got %v", err)
	}
	revoked, err := st.GetDeviceForUser(ctx, userID, dev.ID)
	if err != nil || revoked.RevokedAt == nil || revoked.ElevatedUntil != nil {
		t.Fatalf("revoked device state: %+v err=%v", revoked, err)
	}
	if list, _ := st.ListDevicesForUser(ctx, userID); len(list) != 0 {
		t.Fatalf("revoked devices must not be listed: %+v", list)
	}

	ws := "ws-1"
	for i, action := range []string{"device.paired", "device.elevated", "device.revoked"} {
		e := &domain.AuditEvent{UserID: userID, ActorKind: "device", DeviceID: &dev.ID, Action: action, Detail: "test", CreatedAt: now.Add(time.Duration(i) * time.Second)}
		if i == 1 {
			e.WorkspaceID = &ws
		}
		if err := st.CreateAuditEvent(ctx, e); err != nil {
			t.Fatalf("CreateAuditEvent: %v", err)
		}
	}
	events, err := st.ListAuditEvents(ctx, userID, 2)
	if err != nil || len(events) != 2 || events[0].Action != "device.revoked" || events[1].WorkspaceID == nil {
		t.Fatalf("ListAuditEvents: %+v err=%v", events, err)
	}
}
