//go:build unit

package sessionactive

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

const (
	userID    = "019a0000-0000-7000-8000-000000000001"
	sessionID = "019a0000-0000-7000-8000-000000000002"

	// lookupTimeout is long enough that no lookup reaches it.
	lookupTimeout = time.Hour
)

type storeFunc func(ctx context.Context, p expiresAtParams) (time.Time, error)

func (f storeFunc) ExpiresAt(ctx context.Context, p expiresAtParams) (time.Time, error) {
	return f(ctx, p)
}

// The handler asks the store for the question's session of its user, and
// answers its expiry, active when it's after now:
// one expiring at now has expired, and a session the store doesn't find,
// at the zero time, isn't active.
func TestHandler_Handle(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 17, 9, 30, 0, 0, time.UTC)
	for _, tt := range []struct {
		name      string
		expiresAt time.Time
		active    bool
	}{
		{"unexpired", now.Add(time.Microsecond), true},
		{"expiring now", now, false},
		{"expired", now.Add(-time.Hour), false},
		{"not found", time.Time{}, false},
	} {
		var got expiresAtParams
		h := &Handler{
			store: storeFunc(func(_ context.Context, p expiresAtParams) (time.Time, error) {
				got = p
				return tt.expiresAt, nil
			}),
			lookupTimeout: lookupTimeout,
			now:           func() time.Time { return now },
		}

		answer, err := h.Handle(t.Context(), contract.IsSessionActive{UserID: userID, SessionID: sessionID})
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if want := (contract.IsSessionActiveAnswer{IsActive: tt.active, ExpiresAt: tt.expiresAt}); answer != want {
			t.Errorf("%s: answer: got %+v, want %+v", tt.name, answer, want)
		}
		if want := (expiresAtParams{UserID: userID, ID: sessionID}); got != want {
			t.Errorf("%s: store params: got %+v, want %+v", tt.name, got, want)
		}
	}
}

// The lookup gets the asker's context with a limit.
func TestHandler_Handle_LookupTimeout(t *testing.T) {
	t.Parallel()
	type key struct{}
	var lookup context.Context
	h := NewHandler(storeFunc(func(ctx context.Context, _ expiresAtParams) (time.Time, error) {
		lookup = ctx
		return time.Time{}, nil
	}), lookupTimeout)

	before := time.Now()
	if _, err := h.Handle(context.WithValue(t.Context(), key{}, "asker"), contract.IsSessionActive{}); err != nil {
		t.Fatal(err)
	}
	if lookup.Value(key{}) != "asker" {
		t.Error("the lookup's context isn't derived from the asker's")
	}
	if d, ok := lookup.Deadline(); !ok || d.Before(before.Add(lookupTimeout)) || d.After(time.Now().Add(lookupTimeout)) {
		t.Errorf("lookup deadline: got %v (%t), want %v from its start", d, ok, lookupTimeout)
	}
}

// A store error is returned as is, for the asker to handle, with an answer
// that isn't active.
func TestHandler_Handle_StoreError(t *testing.T) {
	t.Parallel()
	storeErr := errors.New("connection refused")
	h := NewHandler(storeFunc(func(context.Context, expiresAtParams) (time.Time, error) {
		return time.Now().Add(time.Hour), storeErr
	}), lookupTimeout)

	answer, err := h.Handle(t.Context(), contract.IsSessionActive{UserID: userID, SessionID: sessionID})
	if !errors.Is(err, storeErr) {
		t.Errorf("error: got %v, want %v", err, storeErr)
	}
	if answer != (contract.IsSessionActiveAnswer{}) {
		t.Errorf("a failed answer: got %+v, want none", answer)
	}
}

// NewHandler reads the system clock: a session that expires in an hour is
// active.
func TestNewHandler_SystemClock(t *testing.T) {
	t.Parallel()
	expiresAt := time.Now().Add(time.Hour)
	h := NewHandler(storeFunc(func(context.Context, expiresAtParams) (time.Time, error) { return expiresAt, nil }), lookupTimeout)

	answer, err := h.Handle(t.Context(), contract.IsSessionActive{UserID: userID, SessionID: sessionID})
	if err != nil {
		t.Fatal(err)
	}
	if !answer.IsActive {
		t.Error("a session that expires in an hour isn't active")
	}
}
