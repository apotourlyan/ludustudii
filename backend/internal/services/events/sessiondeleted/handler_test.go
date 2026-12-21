//go:build unit

package sessiondeleted

import (
	"strings"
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

// drain returns the events sub holds, and whether it's still open.
func drain(sub *pubsub.Subscription) (events []string, open bool) {
	for {
		select {
		case e, ok := <-sub.Events():
			if !ok {
				return events, false
			}
			events = append(events, string(e))
		default:
			return events, true
		}
	}
}

func newBroker(t *testing.T) *pubsub.Broker {
	t.Helper()
	b, err := pubsub.NewBroker(pubsub.Options{Buffer: 1, Total: 8, PerKey: 8})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// assertEnded fails the test unless sub got session.ended as its last
// event, with an ID and empty data, and closed.
func assertEnded(t *testing.T, sub *pubsub.Subscription) {
	t.Helper()
	events, open := drain(sub)
	if open {
		t.Error("a stream of the ended session is open")
	}
	if len(events) != 1 {
		t.Fatalf("events: got %q, want session.ended alone", events)
	}
	id, rest, _ := strings.Cut(events[0], "\n")
	if !strings.HasPrefix(id, "id: ") || len(id) == len("id: ") {
		t.Errorf("session.ended: got %q, want an ID first", events[0])
	}
	if want := "event: session.ended\ndata: {}\n\n"; rest != want {
		t.Errorf("session.ended: got %q, want %q after its ID", rest, want)
	}
}

// A session that ended, by a logout or the cleanup job, sends
// session.ended to its streams, then closes them, and no other session's,
// the same user's included. Handling the event again closes nothing more.
func TestHandler_Handle(t *testing.T) {
	t.Parallel()
	b := newBroker(t)
	deleted, alsoDeleted := subscribe(t, b, "user", "deleted"), subscribe(t, b, "user", "deleted")
	other, othersUser := subscribe(t, b, "user", "other"), subscribe(t, b, "other", "deleted")
	h := NewHandler(b)

	if err := h.Handle(t.Context(), contract.SessionDeleted{UserID: "user", SessionID: "deleted"}); err != nil {
		t.Fatalf("got %v, want nil", err)
	}
	assertEnded(t, deleted)
	assertEnded(t, alsoDeleted)

	if err := h.Handle(t.Context(), contract.SessionDeleted{UserID: "user", SessionID: "deleted"}); err != nil {
		t.Fatalf("again: got %v, want nil", err)
	}
	for name, sub := range map[string]*pubsub.Subscription{
		"the user's other session's": other, "another user's, of a session with the same ID,": othersUser,
	} {
		if events, open := drain(sub); !open || len(events) != 0 {
			t.Errorf("%s stream: got %q, open %v, want it open without events", name, events, open)
		}
	}
}

// A session that a login or a registration replaced closes its streams
// without session.ended: its client reconnects with the new session.
func TestHandler_Handle_Replaced(t *testing.T) {
	t.Parallel()
	b := newBroker(t)
	replaced, other := subscribe(t, b, "user", "replaced"), subscribe(t, b, "user", "other")
	h := NewHandler(b)

	if err := h.Handle(t.Context(), contract.SessionDeleted{UserID: "user", SessionID: "replaced", Replaced: true}); err != nil {
		t.Fatalf("got %v, want nil", err)
	}
	if events, open := drain(replaced); open || len(events) != 0 {
		t.Errorf("replaced session's stream: got %q, open %v, want it closed without events", events, open)
	}
	if events, open := drain(other); !open || len(events) != 0 {
		t.Errorf("the user's other session's stream: got %q, open %v, want it open without events", events, open)
	}
}
