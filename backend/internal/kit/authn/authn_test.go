//go:build unit

package authn

import "testing"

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
