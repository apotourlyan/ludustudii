//go:build unit

package sessiondeleted

import (
	"slices"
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

// ends records the sessions an endSession it stands in for was asked to
// end, as "userID/sessionID".
type ends struct{ sessions []string }

func (e *ends) endSession(userID, sessionID string) {
	e.sessions = append(e.sessions, userID+"/"+sessionID)
}

// A session that ended, by a logout or the cleanup job, has its streams
// ended with endSession, given the session's IDs, and the broker closes
// none of the user's streams itself: the user's other session's stay open.
func TestHandler_Handle(t *testing.T) {
	t.Parallel()
	b := newBroker(t)
	other := subscribe(t, b, "user", "other")
	var e ends
	h := NewHandler(b, e.endSession)

	if err := h.Handle(t.Context(), contract.SessionDeleted{UserID: "user", SessionID: "deleted"}); err != nil {
		t.Fatalf("got %v, want nil", err)
	}
	if want := []string{"user/deleted"}; !slices.Equal(e.sessions, want) {
		t.Errorf("ended sessions: got %q, want %q", e.sessions, want)
	}
	if events, open := drain(other); !open || len(events) != 0 {
		t.Errorf("the user's other session's stream: got %q, open %v, want it open without events", events, open)
	}
}

// A session that a login or a registration replaced closes its streams
// without session.ended, and doesn't end the session: its client
// reconnects with the new session. Handling the event again closes nothing
// more, and the user's other session keeps its stream.
func TestHandler_Handle_Replaced(t *testing.T) {
	t.Parallel()
	b := newBroker(t)
	replaced, other := subscribe(t, b, "user", "replaced"), subscribe(t, b, "user", "other")
	var e ends
	h := NewHandler(b, e.endSession)

	for range 2 {
		if err := h.Handle(t.Context(), contract.SessionDeleted{UserID: "user", SessionID: "replaced", Replaced: true}); err != nil {
			t.Fatalf("got %v, want nil", err)
		}
	}
	if events, open := drain(replaced); open || len(events) != 0 {
		t.Errorf("replaced session's stream: got %q, open %v, want it closed without events", events, open)
	}
	if events, open := drain(other); !open || len(events) != 0 {
		t.Errorf("the user's other session's stream: got %q, open %v, want it open without events", events, open)
	}
	if len(e.sessions) != 0 {
		t.Errorf("ended sessions: got %q, want none", e.sessions)
	}
}
