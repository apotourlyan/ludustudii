//go:build unit

package authn

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
)

func TestUserID(t *testing.T) {
	t.Parallel()

	if id, ok := UserID(t.Context()); ok || id != "" {
		t.Errorf("anonymous: got %q, %v", id, ok)
	}
	if id, ok := UserID(WithUserID(t.Context(), "")); ok || id != "" {
		t.Errorf("empty ID: got %q, %v; want anonymous", id, ok)
	}
	const want = "019a0000-0000-7000-8000-000000000001"
	if id, ok := UserID(WithUserID(t.Context(), want)); !ok || id != want {
		t.Errorf("authenticated: got %q, %v; want %q, true", id, ok, want)
	}
}

func TestRequire(t *testing.T) {
	t.Parallel()

	anon := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	if got, err := Require(anon); !errors.Is(err, httpkit.ErrUnauthenticated) || got != nil {
		t.Errorf("anonymous: got %v, %v; want nil, %v", got, err, httpkit.ErrUnauthenticated)
	}

	ctx := WithUserID(t.Context(), "019a0000-0000-7000-8000-000000000001")
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	if got, err := Require(r); err != nil || got != r {
		t.Errorf("authenticated: got %p, %v; want %p, nil", got, err, r)
	}
}
