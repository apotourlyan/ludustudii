//go:build unit

package contract

import (
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
)

// Each event's and question's key is the one it was published with, which
// never changes (ADR 0066), however its fields change: the answer to
// IsSessionActive came to carry its session's expiry under the same key.
func TestDispatchKeys(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		keyed dispatch.Keyed
		want  string
	}{
		{SessionDeleted{}, "identity.session_deleted"},
		{IsSessionActive{}, "identity.is_session_active"},
	} {
		if got := tt.keyed.DispatchKey(); got != tt.want {
			t.Errorf("%T: got %q, want %q", tt.keyed, got, tt.want)
		}
	}
}
