//go:build unit

package authn

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
)

const (
	userID    = "019a0000-0000-7000-8000-000000000001"
	sessionID = "019a0000-0000-7000-8000-000000000002"
)

// A context with a session has it, and its user; one without, or with a
// session missing either ID, has neither.
func TestCurrentSession(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		s    *Session
		want Session
	}{
		"anonymous":     {s: nil},
		"no IDs":        {s: &Session{}},
		"no user ID":    {s: &Session{ID: sessionID}},
		"no session ID": {s: &Session{UserID: userID}},
		"authenticated": {s: &Session{ID: sessionID, UserID: userID}, want: Session{ID: sessionID, UserID: userID}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			if tc.s != nil {
				ctx = WithSession(ctx, *tc.s)
			}
			want := tc.want != Session{}
			if s, ok := CurrentSession(ctx); ok != want || s != tc.want {
				t.Errorf("CurrentSession: got %+v, %v; want %+v, %v", s, ok, tc.want, want)
			}
			if id, ok := UserID(ctx); ok != want || id != tc.want.UserID {
				t.Errorf("UserID: got %q, %v; want %q, %v", id, ok, tc.want.UserID, want)
			}
		})
	}
}

func TestRequire(t *testing.T) {
	t.Parallel()

	anon := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	if got, err := Require(anon); !errors.Is(err, httpkit.ErrUnauthenticated) || got != nil {
		t.Errorf("anonymous: got %v, %v; want nil, %v", got, err, httpkit.ErrUnauthenticated)
	}

	ctx := WithSession(t.Context(), Session{ID: sessionID, UserID: userID})
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	if got, err := Require(r); err != nil || got != r {
		t.Errorf("authenticated: got %p, %v; want %p, nil", got, err, r)
	}
}
