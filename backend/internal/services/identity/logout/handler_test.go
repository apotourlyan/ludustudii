//go:build unit

package logout

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/token"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

type mockStore struct {
	deleteFn func(ctx context.Context, tokenHash []byte) error
}

func (m *mockStore) DeleteSession(ctx context.Context, tokenHash []byte) error {
	return m.deleteFn(ctx, tokenHash)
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
// replaces it.
func testHandler(t *testing.T, setup func(*mockStore)) *Handler {
	t.Helper()
	m := &mockStore{deleteFn: func(context.Context, []byte) error {
		t.Fatal("unexpected call to deleteFn")
		return nil
	}}
	if setup != nil {
		setup(m)
	}
	return NewHandler(m)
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
// context.
func TestHandler_Handle(t *testing.T) {
	t.Parallel()

	tok := token.New()
	r, rec := testContext(t, &http.Cookie{Name: domain.SessionCookieName, Value: tok.Value})
	var deleted []byte
	h := testHandler(t, func(m *mockStore) {
		m.deleteFn = func(ctx context.Context, tokenHash []byte) error {
			if ctx != r.Context() {
				t.Error("DeleteSession: got another context than the request's")
			}
			deleted = tokenHash
			return nil
		}
	})

	if err := h.Handle(rec, r); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if !bytes.Equal(deleted, tok.Hash) {
		t.Errorf("deleted hash: got %x, want %x", deleted, tok.Hash)
	}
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
			if err := testHandler(t, nil).Handle(rec, r); err != nil {
				t.Fatalf("handle: %v", err)
			}
			assertLoggedOut(t, rec)
		})
	}
}

// A failed deletion is returned as is, and leaves the cookie alone, so the
// client keeps the token to retry with.
func TestHandler_Handle_StoreError(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("connection refused")
	r, rec := testContext(t, &http.Cookie{Name: domain.SessionCookieName, Value: token.New().Value})
	h := testHandler(t, func(m *mockStore) {
		m.deleteFn = func(context.Context, []byte) error { return storeErr }
	})

	if err := h.Handle(rec, r); !errors.Is(err, storeErr) {
		t.Fatalf("handle: got %v, want %v", err, storeErr)
	}
	if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Errorf("Set-Cookie: got %q, want none", got)
	}
	if len(rec.Header()) != 0 || rec.Body.Len() != 0 {
		t.Errorf("response written: %v %q", rec.Header(), rec.Body.String())
	}
}
