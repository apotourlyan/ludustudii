//go:build unit

package currentsession

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/token"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

const (
	userID    = "019a0000-0000-7000-8000-000000000001"
	sessionID = "019a0000-0000-7000-8000-000000000002"
)

// now is the fixed clock of the test Handler.
var now = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

type mockStore struct {
	findFn func(ctx context.Context, p findSessionParams) (findSessionResult, error)
}

func (m *mockStore) FindSession(ctx context.Context, p findSessionParams) (findSessionResult, error) {
	return m.findFn(ctx, p)
}

// testContext returns a GET /api/sessions/current request whose session
// cookie carries tok, without a cookie when tok is empty, and a recorder for
// the response.
func testContext(t *testing.T, tok string) (*http.Request, *httptest.ResponseRecorder) {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/sessions/current", nil)
	if tok != "" {
		r.AddCookie(&http.Cookie{Name: domain.SessionCookieName, Value: tok})
	}
	return r, httptest.NewRecorder()
}

// testHandler returns a Handler on the fixed clock, with 7 days idle and 30
// in all, whose store fails the test unless setup replaces it.
func testHandler(t *testing.T, setup func(*mockStore)) *Handler {
	t.Helper()
	p, err := domain.NewSessionPolicy(7*24*time.Hour, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	m := &mockStore{findFn: func(context.Context, findSessionParams) (findSessionResult, error) {
		t.Fatal("unexpected call to findFn")
		return findSessionResult{}, nil
	}}
	if setup != nil {
		setup(m)
	}
	return &Handler{store: m, policy: p, now: func() time.Time { return now }}
}

func TestHandler_Handle(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("connection refused")
	tests := []struct {
		name    string
		token   string
		setup   func(*mockStore)
		wantErr error
	}{
		{
			name:    "no cookie",
			wantErr: httpkit.ErrUnauthenticated,
		},
		{
			name:    "malformed cookie",
			token:   "not-a-token",
			wantErr: httpkit.ErrUnauthenticated,
		},
		{
			name:  "session not found",
			token: token.New().Value,
			setup: func(m *mockStore) {
				m.findFn = func(context.Context, findSessionParams) (findSessionResult, error) {
					return findSessionResult{}, kit.ErrNotFound
				}
			},
			wantErr: httpkit.ErrUnauthenticated,
		},
		{
			name:  "store error",
			token: token.New().Value,
			setup: func(m *mockStore) {
				m.findFn = func(context.Context, findSessionParams) (findSessionResult, error) {
					return findSessionResult{}, storeErr
				}
			},
			wantErr: storeErr,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req, rec := testContext(t, tt.token)
			err := testHandler(t, tt.setup).Handle(rec, req)
			if err != tt.wantErr { //nolint:errorlint // The handler returns the error as is.
				t.Fatalf("err: got %v, want %v", err, tt.wantErr)
			}
			if rec.Body.Len() != 0 {
				t.Errorf("body: got %q, want none", rec.Body)
			}
		})
	}
}

// A found session is answered with its user, its times in UTC, whatever
// the store's time zone, and its end the absolute timeout after its
// creation.
func TestHandler_Handle_Session(t *testing.T) {
	t.Parallel()

	req, rec := testContext(t, token.New().Value)
	h := testHandler(t, func(m *mockStore) {
		m.findFn = func(context.Context, findSessionParams) (findSessionResult, error) {
			east := time.FixedZone("UTC+2", 2*60*60)
			return findSessionResult{
				ID:        sessionID,
				ExpiresAt: time.Date(2026, 12, 5, 11, 0, 0, 123456000, east),
				CreatedAt: time.Date(2026, 11, 28, 10, 0, 0, 654321000, east),
				UserID:    userID,
				UserEmail: "user@example.com",
			}, nil
		}
	})
	if err := h.Handle(rec, req); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK {
		t.Errorf("status: got %d, want %d", rec.Code, http.StatusOK)
	}
	const want = `{"id":"` + sessionID + `","expires_at":"2026-12-05T09:00:00.123456Z",` +
		`"ends_at":"2026-12-28T08:00:00.654321Z","user":{"id":"` + userID + `","email":"user@example.com"}}`
	if got := string(bytes.TrimSpace(rec.Body.Bytes())); got != want {
		t.Errorf("body:\n got %s\nwant %s", got, want)
	}
}

// The store gets the request's context, the hash of the cookie's token and
// the handler's clock.
func TestHandler_Handle_StoreArguments(t *testing.T) {
	t.Parallel()

	tok := token.New()
	req, rec := testContext(t, tok.Value)
	called := false
	h := testHandler(t, func(m *mockStore) {
		m.findFn = func(ctx context.Context, p findSessionParams) (findSessionResult, error) {
			called = true
			if ctx != req.Context() {
				t.Error("find session: got a context other than the request's")
			}
			if !bytes.Equal(p.TokenHash, tok.Hash) {
				t.Errorf("find session: got hash %x, want %x", p.TokenHash, tok.Hash)
			}
			if !p.Now.Equal(now) {
				t.Errorf("find session: got now %v, want %v", p.Now, now)
			}
			return findSessionResult{ID: sessionID, UserID: userID, UserEmail: "user@example.com"}, nil
		}
	})
	if err := h.Handle(rec, req); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Error("the store wasn't called")
	}
}
