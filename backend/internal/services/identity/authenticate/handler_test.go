//go:build unit

package authenticate

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/token"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

const (
	userID    = "019a0000-0000-7000-8000-000000000001"
	sessionID = "019a0000-0000-7000-8000-000000000002"
	day       = 24 * time.Hour
)

// The fixed clock of the test Handler.
var now = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

// testPolicy returns the policy of the test Handler: 7 days idle and 30
// days in all.
func testPolicy(t *testing.T) domain.SessionPolicy {
	t.Helper()
	p, err := domain.NewSessionPolicy(7*day, 30*day)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

type mockStore struct {
	findFn  func(ctx context.Context, p findSessionParams) (findSessionResult, error)
	touchFn func(ctx context.Context, p touchSessionParams) error
}

func (m *mockStore) FindSession(ctx context.Context, p findSessionParams) (findSessionResult, error) {
	return m.findFn(ctx, p)
}

func (m *mockStore) TouchSession(ctx context.Context, p touchSessionParams) error {
	return m.touchFn(ctx, p)
}

// testHandler returns a Handler on the fixed clock and policy whose store
// fails the test unless setup replaces it.
func testHandler(t *testing.T, setup func(*mockStore)) *Handler {
	t.Helper()
	s := &mockStore{
		findFn: func(context.Context, findSessionParams) (findSessionResult, error) {
			t.Fatal("unexpected call to findFn")
			return findSessionResult{}, nil
		},
		touchFn: func(context.Context, touchSessionParams) error {
			t.Fatal("unexpected call to touchFn")
			return nil
		},
	}
	if setup != nil {
		setup(s)
	}
	return &Handler{
		store:  s,
		policy: testPolicy(t),
		now:    func() time.Time { return now },
	}
}

// assertAnonymous fails the test unless Handle returned r itself, without a
// session, and no error.
func assertAnonymous(t *testing.T, r, got *http.Request, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("got error %v; want none", err)
	}
	if got != r {
		t.Error("got a request other than the original; want it unchanged")
	}
	if s, ok := authn.CurrentSession(got.Context()); ok {
		t.Errorf("got session %+v; want anonymous", s)
	}
}

// assertSession fails the test unless Handle returned a request carrying
// the session with id and its user, and no error.
func assertSession(t *testing.T, got *http.Request, err error, id, user string) {
	t.Helper()
	if err != nil {
		t.Fatalf("got error %v; want none", err)
	}
	want := authn.Session{ID: id, UserID: user}
	if s, ok := authn.CurrentSession(got.Context()); !ok || s != want {
		t.Errorf("got session %+v (%t); want %+v", s, ok, want)
	}
}

// assertExtendsNothing fails the test unless Extend records nothing for r,
// which the test store's default TouchSession checks, and returns r itself.
func assertExtendsNothing(t *testing.T, h *Handler, r *http.Request) {
	t.Helper()
	got, err := h.Extend(r)
	if err != nil || got != r {
		t.Errorf("Extend: got error %v, same request %t; want none and r itself", err, got == r)
	}
}

// newRequest returns a request carrying cookie, when not nil.
func newRequest(t *testing.T, cookie *http.Cookie) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/learning-cards", nil)
	if cookie != nil {
		r.AddCookie(cookie)
	}
	return r
}

// sessionCookie returns a session cookie carrying a new token, and the
// token.
func sessionCookie() (*http.Cookie, token.Token) {
	tok := token.New()
	return &http.Cookie{Name: domain.SessionCookieName, Value: tok.Value}, tok
}

// Without a session cookie whose value is a token, the request stays
// anonymous and the store isn't asked.
func TestHandler_NoToken(t *testing.T) {
	t.Parallel()

	tok := token.New()
	for name, cookie := range map[string]*http.Cookie{
		"no cookie":       nil,
		"another cookie":  {Name: "session", Value: tok.Value},
		"malformed value": {Name: domain.SessionCookieName, Value: "not-a-token"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRequest(t, cookie)
			h := testHandler(t, nil)
			got, err := h.Handle(r)
			assertAnonymous(t, r, got, err)
			assertExtendsNothing(t, h, got)
		})
	}
}

func TestHandler_NotFound(t *testing.T) {
	t.Parallel()

	h := testHandler(t, func(s *mockStore) {
		s.findFn = func(context.Context, findSessionParams) (findSessionResult, error) {
			return findSessionResult{}, kit.ErrNotFound
		}
	})
	cookie, _ := sessionCookie()
	r := newRequest(t, cookie)
	got, err := h.Handle(r)
	assertAnonymous(t, r, got, err)
	assertExtendsNothing(t, h, got)
}

// A session used within the touch interval carries itself and its user,
// and Extend records nothing. The store gets the hash of the cookie's
// token, the clock's time and the request's context.
func TestHandler_Recent(t *testing.T) {
	t.Parallel()

	cookie, tok := sessionCookie()
	r := newRequest(t, cookie)
	h := testHandler(t, func(s *mockStore) {
		s.findFn = func(ctx context.Context, p findSessionParams) (findSessionResult, error) {
			if ctx != r.Context() {
				t.Error("find: got a context other than the request's")
			}
			if !bytes.Equal(p.TokenHash, tok.Hash) {
				t.Errorf("find: got hash %x, want the cookie token's %x", p.TokenHash, tok.Hash)
			}
			if !p.Now.Equal(now) {
				t.Errorf("find: got now %v, want %v", p.Now, now)
			}
			return findSessionResult{
				ID: sessionID, UserID: userID,
				LastSeenAt: now.Add(-domain.SessionTouchInterval + time.Second), CreatedAt: now.Add(-day),
			}, nil
		}
	})
	got, err := h.Handle(r)
	assertSession(t, got, err, sessionID, userID)
	assertExtendsNothing(t, h, got)
}

// A session last used a touch interval ago or more carries itself and its
// user, and Handle records nothing: Extend records this use, with its
// expiry recomputed from its creation and now, with the context Handle
// returned.
func TestHandler_Stale(t *testing.T) {
	t.Parallel()

	createdAt := now.Add(-2 * day)
	cookie, _ := sessionCookie()
	r := newRequest(t, cookie)
	h := testHandler(t, func(s *mockStore) {
		s.findFn = func(context.Context, findSessionParams) (findSessionResult, error) {
			return findSessionResult{
				ID: sessionID, UserID: userID,
				LastSeenAt: now.Add(-domain.SessionTouchInterval), CreatedAt: createdAt,
			}, nil
		}
	})
	got, err := h.Handle(r)
	assertSession(t, got, err, sessionID, userID)

	var touched bool
	h.store.(*mockStore).touchFn = func(ctx context.Context, p touchSessionParams) error {
		touched = true
		if ctx != got.Context() {
			t.Error("touch: got a context other than the one Handle returned")
		}
		want := testPolicy(t).ExpiresAt(createdAt, now)
		if p.ID != sessionID || !p.LastSeenAt.Equal(now) || !p.ExpiresAt.Equal(want) {
			t.Errorf("touch: got %+v, want {ID:%s LastSeenAt:%v ExpiresAt:%v}", p, sessionID, now, want)
		}
		return nil
	}
	extended, err := h.Extend(got)
	if err != nil || extended != got {
		t.Errorf("Extend: got error %v, same request %t; want none and its request", err, extended == got)
	}
	if !touched {
		t.Error("the stale session wasn't touched")
	}
}

// A session that needs a touch at its absolute limit counts as expired,
// whatever its stored expiry says, and isn't touched.
func TestHandler_AbsoluteLimit(t *testing.T) {
	t.Parallel()

	h := testHandler(t, func(s *mockStore) {
		s.findFn = func(context.Context, findSessionParams) (findSessionResult, error) {
			return findSessionResult{
				ID: sessionID, UserID: userID,
				LastSeenAt: now.Add(-day), CreatedAt: now.Add(-30 * day),
			}, nil
		}
	})
	cookie, _ := sessionCookie()
	r := newRequest(t, cookie)
	got, err := h.Handle(r)
	assertAnonymous(t, r, got, err)
	assertExtendsNothing(t, h, got)
}

// A store error is returned as is, along with a nil request: FindSession's
// by Handle, TouchSession's by Extend.
func TestHandler_StoreErrors(t *testing.T) {
	t.Parallel()

	stale := findSessionResult{
		ID: sessionID, UserID: userID,
		LastSeenAt: now.Add(-time.Hour), CreatedAt: now.Add(-day),
	}
	for name, setup := range map[string]func(*mockStore, error){
		"find": func(s *mockStore, err error) {
			s.findFn = func(context.Context, findSessionParams) (findSessionResult, error) {
				return findSessionResult{}, err
			}
		},
		"touch": func(s *mockStore, err error) {
			s.findFn = func(context.Context, findSessionParams) (findSessionResult, error) { return stale, nil }
			s.touchFn = func(context.Context, touchSessionParams) error { return err }
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			storeErr := errors.New(name + " failed")
			h := testHandler(t, func(s *mockStore) { setup(s, storeErr) })
			cookie, _ := sessionCookie()
			got, err := h.Handle(newRequest(t, cookie))
			if name == "touch" {
				if err != nil {
					t.Fatalf("Handle: got error %v, want none", err)
				}
				got, err = h.Extend(got)
			}
			if got != nil {
				t.Error("got a request along with the error; want nil")
			}
			if err != storeErr { //nolint:errorlint // Handle must return the store's error as is.
				t.Errorf("got error %v, want %v", err, storeErr)
			}
		})
	}
}
