//go:build unit

package sessiondeleted

import (
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

func subscribe(t *testing.T, b *pubsub.Broker, userID, sessionID string) *pubsub.Subscription {
	t.Helper()
	sub, err := b.Subscribe(userID, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sub.Close)
	return sub
}

func isClosed(sub *pubsub.Subscription) bool {
	select {
	case _, open := <-sub.Events():
		return !open
	default:
		return false
	}
}

// A deleted session's streams end, and no other session's, the same
// user's included. Handling the event again closes nothing more.
func TestHandler_Handle(t *testing.T) {
	t.Parallel()
	b, err := pubsub.NewBroker(pubsub.Options{Buffer: 1, Total: 8, PerKey: 8})
	if err != nil {
		t.Fatal(err)
	}
	deleted, alsoDeleted := subscribe(t, b, "user", "deleted"), subscribe(t, b, "user", "deleted")
	other, othersUser := subscribe(t, b, "user", "other"), subscribe(t, b, "other", "deleted")
	h := NewHandler(b)

	for range 2 {
		if err := h.Handle(t.Context(), contract.SessionDeleted{UserID: "user", SessionID: "deleted"}); err != nil {
			t.Fatalf("got %v, want nil", err)
		}
		if !isClosed(deleted) || !isClosed(alsoDeleted) {
			t.Error("a stream of the deleted session is open")
		}
		if isClosed(other) {
			t.Error("the user's other session's stream closed")
		}
		if isClosed(othersUser) {
			t.Error("another user's stream of a session with the same ID closed")
		}
	}
}
