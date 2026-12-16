//go:build unit

package events

import "testing"

// OnSessionDeleted ends the session's subscriptions, and not another
// session's of the same user. Reporting the session again closes nothing.
func TestService_SessionDeleted(t *testing.T) {
	t.Parallel()
	s := newService(t)
	deleted, other := subscribe(t, s, "user", "deleted"), subscribe(t, s, "user", "other")

	s.OnSessionDeleted(t.Context(), "user", "deleted")

	assertClosed(t, deleted, "the deleted session's subscription")
	assertOpen(t, other, "another session's subscription")

	s.OnSessionDeleted(t.Context(), "user", "deleted")

	assertOpen(t, other, "another session's subscription, after a repeat")
}
