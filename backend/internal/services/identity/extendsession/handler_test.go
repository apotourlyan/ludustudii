//go:build unit

package extendsession

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

const sessionID = "019a0000-0000-7000-8000-000000000002"

// use is the session use the tests' requests carry.
var use = domain.SessionUse{
	ID:         sessionID,
	LastSeenAt: time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC),
	ExpiresAt:  time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC),
}

type mockStore struct {
	touchFn func(ctx context.Context, p touchSessionParams) error
}

func (m *mockStore) TouchSession(ctx context.Context, p touchSessionParams) error {
	return m.touchFn(ctx, p)
}

// newRequest returns a request whose context carries u, when not nil.
func newRequest(t *testing.T, u *domain.SessionUse) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/learning-cards", nil)
	if u != nil {
		r = r.WithContext(domain.WithSessionUse(r.Context(), *u))
	}
	return r
}

// Without a pending use, Handle records nothing and returns r itself.
func TestHandler_NoUse(t *testing.T) {
	t.Parallel()

	h := NewHandler(&mockStore{touchFn: func(context.Context, touchSessionParams) error {
		t.Fatal("unexpected call to touchFn")
		return nil
	}})
	r := newRequest(t, nil)
	got, err := h.Handle(r)
	if err != nil || got != r {
		t.Errorf("got error %v, same request %t; want none and r itself", err, got == r)
	}
}

// With a pending use, Handle records it with the request's context and
// returns r itself.
func TestHandler_Use(t *testing.T) {
	t.Parallel()

	r := newRequest(t, &use)
	touched := false
	h := NewHandler(&mockStore{touchFn: func(ctx context.Context, p touchSessionParams) error {
		touched = true
		if ctx != r.Context() {
			t.Error("touch: got a context other than the request's")
		}
		want := touchSessionParams{ID: use.ID, LastSeenAt: use.LastSeenAt, ExpiresAt: use.ExpiresAt}
		if p != want {
			t.Errorf("touch: got %+v, want %+v", p, want)
		}
		return nil
	}})
	got, err := h.Handle(r)
	if err != nil || got != r {
		t.Errorf("got error %v, same request %t; want none and r itself", err, got == r)
	}
	if !touched {
		t.Error("the pending use wasn't recorded")
	}
}

// A store error is returned as is, along with a nil request.
func TestHandler_StoreError(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("touch failed")
	h := NewHandler(&mockStore{touchFn: func(context.Context, touchSessionParams) error { return storeErr }})
	got, err := h.Handle(newRequest(t, &use))
	if got != nil {
		t.Error("got a request along with the error; want nil")
	}
	if err != storeErr { //nolint:errorlint // Handle must return the store's error as is.
		t.Errorf("got error %v, want %v", err, storeErr)
	}
}
