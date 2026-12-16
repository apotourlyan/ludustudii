//go:build unit

package logout

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/token"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

const (
	userID    = "019a0000-0000-7000-8000-000000000001"
	sessionID = "019a0000-0000-7000-8000-000000000002"
)

type mockStore struct {
	deleteFn func(ctx context.Context, tokenHash []byte) (*deleteSessionResult, error)
}

func (m *mockStore) DeleteSession(ctx context.Context, tokenHash []byte) (*deleteSessionResult, error) {
	return m.deleteFn(ctx, tokenHash)
}

// recordingListener records the sessions reported to it, as "user/session",
// and whether a report came with a context that can be cancelled.
type recordingListener struct {
	deleted     []string
	cancellable bool
}

func (l *recordingListener) OnSessionDeleted(ctx context.Context, userID, sessionID string) {
	l.deleted = append(l.deleted, userID+"/"+sessionID)
	l.cancellable = l.cancellable || ctx.Done() != nil
}

// testContext returns a DELETE /api/sessions/current request carrying
// cookies, and a recorder for the response.
func testContext(t *testing.T, cookies ...*http.Cookie) (*http.Request, *httptest.ResponseRecorder) {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/api/sessions/current", nil)
	for _, c := range cookies {
		r.AddCookie(c)
	}
	return r, httptest.NewRecorder()
}

// testHandler returns a Handler whose store fails the test unless setup
// replaces it, and the listener it reports to.
func testHandler(t *testing.T, setup func(*mockStore)) (*Handler, *recordingListener) {
	t.Helper()
	m := &mockStore{deleteFn: func(context.Context, []byte) (*deleteSessionResult, error) {
		t.Fatal("unexpected call to deleteFn")
		return nil, nil //nolint:nilnil // Unreachable: t.Fatal stops the test.
	}}
	if setup != nil {
		setup(m)
	}
	l := &recordingListener{}
	return NewHandler(m, l), l
}

// assertReported checks that l was told of want, "user/session", and no
// other, each with a context the request's end doesn't cancel.
func assertReported(t *testing.T, l *recordingListener, want ...string) {
	t.Helper()
	if !slices.Equal(l.deleted, want) {
		t.Errorf("reported: got %q, want %q", l.deleted, want)
	}
	if l.cancellable {
		t.Error("reported with a context the request's end cancels")
	}
}

// assertLoggedOut checks that rec is a 204 with no body whose only
// Set-Cookie expires the session cookie.
func assertLoggedOut(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusNoContent {
		t.Errorf("status: got %d, want 204", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body: got %q, want none", rec.Body.String())
	}
	got := rec.Header().Values("Set-Cookie")
	if want := domain.ExpiredSessionCookie().String(); len(got) != 1 || got[0] != want {
		t.Errorf("Set-Cookie: got %q, want only %q", got, want)
	}
}

// A carried token's session is deleted by its hash, with the request's
// context, and reported.
func TestHandler_Handle(t *testing.T) {
	t.Parallel()

	tok := token.New()
	r, rec := testContext(t, &http.Cookie{Name: domain.SessionCookieName, Value: tok.Value})
	var deleted []byte
	h, l := testHandler(t, func(m *mockStore) {
		m.deleteFn = func(ctx context.Context, tokenHash []byte) (*deleteSessionResult, error) {
			if ctx != r.Context() {
				t.Error("DeleteSession: got another context than the request's")
			}
			deleted = tokenHash
			return &deleteSessionResult{SessionID: sessionID, UserID: userID}, nil
		}
	})

	if err := h.Handle(rec, r); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if !bytes.Equal(deleted, tok.Hash) {
		t.Errorf("deleted hash: got %x, want %x", deleted, tok.Hash)
	}
	assertReported(t, l, userID+"/"+sessionID)
	assertLoggedOut(t, rec)
}

// A token whose session doesn't exist deletes nothing, so nothing is
// reported, and the cookie still expires.
func TestHandler_Handle_UnknownSession(t *testing.T) {
	t.Parallel()

	r, rec := testContext(t, &http.Cookie{Name: domain.SessionCookieName, Value: token.New().Value})
	h, l := testHandler(t, func(m *mockStore) {
		m.deleteFn = func(context.Context, []byte) (*deleteSessionResult, error) {
			return nil, nil //nolint:nilnil // Nil means no session had the token.
		}
	})

	if err := h.Handle(rec, r); err != nil {
		t.Fatalf("handle: %v", err)
	}
	assertReported(t, l)
	assertLoggedOut(t, rec)
}

// Without a token, nothing is deleted, and the cookie still expires.
func TestHandler_Handle_NoToken(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name   string
		cookie *http.Cookie
	}{
		{"no cookie", nil},
		{"another cookie", &http.Cookie{Name: "session", Value: token.New().Value}},
		{"malformed value", &http.Cookie{Name: domain.SessionCookieName, Value: "not-a-token"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var cookies []*http.Cookie
			if tt.cookie != nil {
				cookies = append(cookies, tt.cookie)
			}
			r, rec := testContext(t, cookies...)
			h, l := testHandler(t, nil)
			if err := h.Handle(rec, r); err != nil {
				t.Fatalf("handle: %v", err)
			}
			assertReported(t, l)
			assertLoggedOut(t, rec)
		})
	}
}

// A failed deletion is returned as is, reports nothing, and leaves the
// cookie alone, so the client keeps the token to retry with.
func TestHandler_Handle_StoreError(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("connection refused")
	r, rec := testContext(t, &http.Cookie{Name: domain.SessionCookieName, Value: token.New().Value})
	h, l := testHandler(t, func(m *mockStore) {
		m.deleteFn = func(context.Context, []byte) (*deleteSessionResult, error) {
			return nil, storeErr
		}
	})

	if err := h.Handle(rec, r); !errors.Is(err, storeErr) {
		t.Fatalf("handle: got %v, want %v", err, storeErr)
	}
	assertReported(t, l)
	if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Errorf("Set-Cookie: got %q, want none", got)
	}
	if len(rec.Header()) != 0 || rec.Body.Len() != 0 {
		t.Errorf("response written: %v %q", rec.Header(), rec.Body.String())
	}
}
