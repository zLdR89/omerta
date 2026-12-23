package auth

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestOnlyOneFirstUserBecomesAdmin(t *testing.T) {
	ctx := context.Background()
	svc, st := newTestAuthService(t)
	svc.SetDisableRegistration(true)
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, _ = svc.Register(ctx, fmt.Sprintf("u%d@example.test", i), "super-strong-pass-123", "", "")
		}()
	}
	wg.Wait()
	if n, err := st.CountUsers(ctx); err != nil || n != 1 {
		t.Fatalf("%d users registered at once on an invite-only server (%v)", n, err)
	}
}

func TestUnknownEmailTakesAsLongAsAWrongPassword(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestAuthService(t)
	if _, _, err := svc.Register(ctx, "known@example.test", "super-strong-pass-123", "", ""); err != nil {
		t.Fatal(err)
	}
	_ = unknownUserHash()
	took := func(email string) time.Duration {
		best := time.Hour
		for range 3 {
			start := time.Now()
			if _, err := svc.verifyCredentials(ctx, email, "wrong-password-1"); !errors.Is(err, ErrInvalidCreds) {
				t.Fatal(err)
			}
			best = min(best, time.Since(start))
		}
		return best
	}
	if known, unknown := took("known@example.test"), took("nobody@example.test"); unknown < known/4 {
		t.Errorf("unknown email answers in %v, a known one in %v", unknown, known)
	}
}

func TestThrottleSurvivesFloods(t *testing.T) {
	now := time.Now()
	th := newAccountThrottle()
	for range throttleFreeFailures + 3 {
		th.fail("target@example.test", now)
	}
	for i := range 3 * throttleMaxTracked {
		th.fail(fmt.Sprintf("%d@example.test", i), now)
	}
	if th.check("target@example.test", now) == nil {
		t.Error("a flood of other emails lifted the delay")
	}
	if len(th.entries) > throttleMaxTracked {
		t.Errorf("%d tracked accounts", len(th.entries))
	}
}
