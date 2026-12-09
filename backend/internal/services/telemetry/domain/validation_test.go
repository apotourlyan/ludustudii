//go:build unit

package domain

import (
	"strings"
	"testing"
)

// A request ID is optional, and when present follows the X-Request-Id
// header's rules.
func TestValidOptionalRequestID(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		val  string
		want bool
	}{
		{"", true},
		{"a", true},
		{"Client-1.2_x", true},
		{strings.Repeat("a", 128), true},
		{strings.Repeat("a", 129), false},
		{"client/id", false},
		{"client id", false},
		{"clïent", false},
	} {
		if got := ValidOptionalRequestID(tc.val); got != tc.want {
			t.Errorf("ValidOptionalRequestID(%q): got %v, want %v", tc.val, got, tc.want)
		}
	}
}
