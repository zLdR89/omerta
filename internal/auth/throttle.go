package auth

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	throttleFreeFailures = 5
	throttleMaxDelay     = 30 * time.Second
	throttleForget       = 15 * time.Minute
	throttleMaxTracked   = 4096
)

// TooManyAttemptsError asks the caller to wait before the next password check of an account.
type TooManyAttemptsError struct{ RetryAfter time.Duration }

func (e *TooManyAttemptsError) Error() string {
	return fmt.Sprintf("too many failed attempts; try again in %d seconds", e.Seconds())
}

// Seconds is the wait rounded up to whole seconds, at least one.
func (e *TooManyAttemptsError) Seconds() int {
	return max(1, int((e.RetryAfter+time.Second-1)/time.Second))
}

type throttleEntry struct {
	failures int
	last     time.Time
	next     time.Time
}

// accountThrottle slows password guessing per account, whatever IP it comes from: after a
// few failures each further one adds a short, growing delay. It never locks an account:
// the delay is capped and attempts made while waiting do not extend it. Unknown emails are
// tracked alike, so the delay does not tell whether an account exists.
type accountThrottle struct {
	mu      sync.Mutex
	entries map[string]throttleEntry
}

func newAccountThrottle() *accountThrottle {
	return &accountThrottle{entries: map[string]throttleEntry{}}
}

func throttleKey(email string) string { return HashToken(strings.ToLower(strings.TrimSpace(email))) }

func (t *accountThrottle) check(email string, now time.Time) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if e, ok := t.entries[throttleKey(email)]; ok && now.Before(e.next) {
		return &TooManyAttemptsError{RetryAfter: e.next.Sub(now)}
	}
	return nil
}

func (t *accountThrottle) fail(email string, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.entries) >= throttleMaxTracked {
		for k, e := range t.entries {
			if now.Sub(e.last) > throttleForget {
				delete(t.entries, k)
			}
		}
		if len(t.entries) >= throttleMaxTracked {
			t.evict()
		}
	}
	k := throttleKey(email)
	e := t.entries[k]
	if now.Sub(e.last) > throttleForget {
		e = throttleEntry{}
	}
	e.failures++
	e.last = now
	if over := e.failures - throttleFreeFailures; over >= 0 {
		e.next = now.Add(min(time.Second<<min(over, 10), throttleMaxDelay))
	}
	t.entries[k] = e
}

// evict makes room under floods. Accounts with few failures go first, so a flood of other
// emails does not lift the delay of the one being guessed.
func (t *accountThrottle) evict() {
	room := throttleMaxTracked / 8
	for _, delayed := range []bool{false, true} {
		for k, e := range t.entries {
			if room == 0 {
				return
			}
			if (e.failures >= throttleFreeFailures) == delayed {
				delete(t.entries, k)
				room--
			}
		}
	}
}

func (t *accountThrottle) succeed(email string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.entries, throttleKey(email))
}
