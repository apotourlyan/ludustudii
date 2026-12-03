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

// The fixed clock of the test Middleware.
var now = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

// testPolicy returns the policy of the test Middleware: 7 days idle and 30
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
	findFn  func(ctx context.Context, tokenHash []byte, now time.Time) (findSessionResult, error)
	touchFn func(ctx context.Context, id string, lastSeenAt, expiresAt time.Time) error
}

func (m *mockStore) FindSession(ctx context.Context, tokenHash []byte, now time.Time) (findSessionResult, error) {
	return m.findFn(ctx, tokenHash, now)
}

func (m *mockStore) TouchSession(ctx context.Context, id string, lastSeenAt, expiresAt time.Time) error {
	return m.touchFn(ctx, id, lastSeenAt, expiresAt)
}

// testMiddleware returns a Middleware on the fixed clock and policy whose
// store fails the test unless setup replaces it, and whose onError records
// the error it gets and answers 500.
func testMiddleware(t *testing.T, setup func(*mockStore)) (*Middleware, *error) {
	t.Helper()
	s := &mockStore{
		findFn: func(context.Context, []byte, time.Time) (findSessionResult, error) {
			t.Fatal("unexpected call to findFn")
			return findSessionResult{}, nil
		},
		touchFn: func(context.Context, string, time.Time, time.Time) error {
			t.Fatal("unexpected call to touchFn")
			return nil
		},
	}
	if setup != nil {
		setup(s)
	}
	var reported error
	m := &Middleware{
		store:  s,
		policy: testPolicy(t),
		onError: func(w http.ResponseWriter, _ *http.Request, err error) {
			reported = err
			w.WriteHeader(http.StatusInternalServerError)
		},
		now: func() time.Time { return now },
	}
	return m, &reported
}

// result is what a request through the middleware led to.
type result struct {
	ran  bool   // whether next ran
	user string // the user next found, "" for anonymous
	err  error  // the error onError got
}

// serve sends r through m to a handler that records the user it finds.
func serve(t *testing.T, m *Middleware, reported *error, r *http.Request) result {
	t.Helper()
	var res result
	m.Wrap(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		res.ran = true
		res.user, _ = authn.UserID(r.Context())
	})).ServeHTTP(httptest.NewRecorder(), r)
	res.err = *reported
	return res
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
func TestMiddleware_NoToken(t *testing.T) {
	t.Parallel()

	tok := token.New()
	for name, cookie := range map[string]*http.Cookie{
		"no cookie":       nil,
		"another cookie":  {Name: "session", Value: tok.Value},
		"malformed value": {Name: domain.SessionCookieName, Value: "not-a-token"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m, reported := testMiddleware(t, nil)
			res := serve(t, m, reported, newRequest(t, cookie))
			if !res.ran || res.user != "" || res.err != nil {
				t.Errorf("got %+v; want anonymous", res)
			}
		})
	}
}

func TestMiddleware_NotFound(t *testing.T) {
	t.Parallel()

	m, reported := testMiddleware(t, func(s *mockStore) {
		s.findFn = func(context.Context, []byte, time.Time) (findSessionResult, error) {
			return findSessionResult{}, kit.ErrNotFound
		}
	})
	cookie, _ := sessionCookie()
	res := serve(t, m, reported, newRequest(t, cookie))
	if !res.ran || res.user != "" || res.err != nil {
		t.Errorf("got %+v; want anonymous", res)
	}
}

// A session used within the touch interval carries its user without a
// touch. The store gets the hash of the cookie's token, the clock's time and
// the request's context.
func TestMiddleware_Recent(t *testing.T) {
	t.Parallel()

	cookie, tok := sessionCookie()
	r := newRequest(t, cookie)
	m, reported := testMiddleware(t, func(s *mockStore) {
		s.findFn = func(ctx context.Context, tokenHash []byte, at time.Time) (findSessionResult, error) {
			if ctx != r.Context() {
				t.Error("find: got a context other than the request's")
			}
			if !bytes.Equal(tokenHash, tok.Hash) {
				t.Errorf("find: got hash %x, want the cookie token's %x", tokenHash, tok.Hash)
			}
			if !at.Equal(now) {
				t.Errorf("find: got now %v, want %v", at, now)
			}
			return findSessionResult{
				ID: sessionID, UserID: userID,
				LastSeenAt: now.Add(-domain.SessionTouchInterval + time.Second), CreatedAt: now.Add(-day),
			}, nil
		}
	})
	res := serve(t, m, reported, r)
	if !res.ran || res.user != userID || res.err != nil {
		t.Errorf("got %+v; want user %q", res, userID)
	}
}

// A session last used a touch interval ago or more records this use, with
// its expiry recomputed from its creation and now, and carries its user.
func TestMiddleware_Stale(t *testing.T) {
	t.Parallel()

	createdAt := now.Add(-2 * day)
	cookie, _ := sessionCookie()
	r := newRequest(t, cookie)
	var touched bool
	m, reported := testMiddleware(t, func(s *mockStore) {
		s.findFn = func(context.Context, []byte, time.Time) (findSessionResult, error) {
			return findSessionResult{
				ID: sessionID, UserID: userID,
				LastSeenAt: now.Add(-domain.SessionTouchInterval), CreatedAt: createdAt,
			}, nil
		}
		s.touchFn = func(ctx context.Context, id string, lastSeenAt, expiresAt time.Time) error {
			touched = true
			if ctx != r.Context() {
				t.Error("touch: got a context other than the request's")
			}
			want := testPolicy(t).ExpiresAt(createdAt, now)
			if id != sessionID || !lastSeenAt.Equal(now) || !expiresAt.Equal(want) {
				t.Errorf("touch: got (%s, %v, %v), want (%s, %v, %v)", id, lastSeenAt, expiresAt, sessionID, now, want)
			}
			return nil
		}
	})
	res := serve(t, m, reported, r)
	if !touched {
		t.Error("the stale session wasn't touched")
	}
	if !res.ran || res.user != userID || res.err != nil {
		t.Errorf("got %+v; want user %q", res, userID)
	}
}

// A session that needs a touch at its absolute limit counts as expired,
// whatever its stored expiry says, and isn't touched.
func TestMiddleware_AbsoluteLimit(t *testing.T) {
	t.Parallel()

	m, reported := testMiddleware(t, func(s *mockStore) {
		s.findFn = func(context.Context, []byte, time.Time) (findSessionResult, error) {
			return findSessionResult{
				ID: sessionID, UserID: userID,
				LastSeenAt: now.Add(-day), CreatedAt: now.Add(-30 * day),
			}, nil
		}
	})
	cookie, _ := sessionCookie()
	res := serve(t, m, reported, newRequest(t, cookie))
	if !res.ran || res.user != "" || res.err != nil {
		t.Errorf("got %+v; want anonymous", res)
	}
}

// A store error goes to onError as is, and next doesn't run.
func TestMiddleware_StoreErrors(t *testing.T) {
	t.Parallel()

	stale := findSessionResult{
		ID: sessionID, UserID: userID,
		LastSeenAt: now.Add(-time.Hour), CreatedAt: now.Add(-day),
	}
	for name, setup := range map[string]func(*mockStore, error){
		"find": func(s *mockStore, err error) {
			s.findFn = func(context.Context, []byte, time.Time) (findSessionResult, error) {
				return findSessionResult{}, err
			}
		},
		"touch": func(s *mockStore, err error) {
			s.findFn = func(context.Context, []byte, time.Time) (findSessionResult, error) { return stale, nil }
			s.touchFn = func(context.Context, string, time.Time, time.Time) error { return err }
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			storeErr := errors.New(name + " failed")
			m, reported := testMiddleware(t, func(s *mockStore) { setup(s, storeErr) })
			cookie, _ := sessionCookie()
			res := serve(t, m, reported, newRequest(t, cookie))
			if res.ran {
				t.Error("next ran after a store error")
			}
			if res.err != storeErr { //nolint:errorlint // onError must get the store's error as is.
				t.Errorf("onError: got %v, want %v", res.err, storeErr)
			}
		})
	}
}
