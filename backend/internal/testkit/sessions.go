package testkit

import (
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/services/identity/sessions"
)

// SessionPolicy returns the session policy with the production timeouts: 7
// days idle and 30 days in all. It fails the test if the policy can't be
// built.
func SessionPolicy(t *testing.T) sessions.Policy {
	t.Helper()
	p, err := sessions.NewPolicy(7*24*time.Hour, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
