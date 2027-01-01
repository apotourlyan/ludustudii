//go:build unit

package events

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	identity "github.com/apotourlyan/ludustudii/internal/services/identity/contract"
	lcards "github.com/apotourlyan/ludustudii/internal/services/lcards/contract"
)

func validConfig() Config {
	return Config{
		StreamLimit:        2000,
		StreamLimitPerUser: 8,
	}
}

// noAsker returns an Asker on a dispatcher that's never checked, for the
// tests that don't ask: asking through it panics.
func noLog() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func noAsker() *dispatch.Asker {
	return dispatch.New(noLog()).Asker()
}

func newService(t *testing.T) *Service {
	t.Helper()
	s, err := New(noLog(), noAsker(), validConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func subscribe(t *testing.T, s *Service, userID, sessionID string) *pubsub.Subscription {
	t.Helper()
	sub, err := s.broker.Subscribe(userID, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	return sub
}

func assertOpen(t *testing.T, sub *pubsub.Subscription, name string) {
	t.Helper()
	select {
	case <-sub.Events():
		t.Errorf("%s got an event or closed", name)
	default:
	}
}

func assertClosed(t *testing.T, sub *pubsub.Subscription, name string) {
	t.Helper()
	select {
	case _, open := <-sub.Events():
		if open {
			t.Errorf("%s got an event", name)
		}
	default:
		t.Errorf("%s is open", name)
	}
}

// A nil logger is a wiring error, so New panics rather than report it.
func TestNew_NilLog(t *testing.T) {
	t.Parallel()
	defer func() {
		if got, want := recover(), "events.New: log is nil"; got != want {
			t.Errorf("panic: got %v, want %q", got, want)
		}
	}()
	_, _ = New(nil, noAsker(), validConfig())
	t.Error("New returned with a nil logger")
}

// A nil asker is a wiring error, so New panics rather than report it.
func TestNew_NilAsker(t *testing.T) {
	t.Parallel()
	defer func() {
		if got, want := recover(), "events.New: asker is nil"; got != want {
			t.Errorf("panic: got %v, want %q", got, want)
		}
	}()
	_, _ = New(noLog(), nil, validConfig())
	t.Error("New returned with a nil asker")
}

// The service declares the questions it asks: IsSessionActive, which
// identity answers, and LatestChange, which lcards does.
func TestService_Asks(t *testing.T) {
	t.Parallel()
	want := []dispatch.Question{
		dispatch.QuestionOf[identity.IsSessionActive, identity.IsSessionActiveAnswer](),
		dispatch.QuestionOf[lcards.LatestChange, lcards.LatestChangeAnswer](),
	}
	if got := newService(t).Asks(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestNew(t *testing.T) {
	t.Parallel()
	cfg := validConfig()
	if _, err := New(noLog(), noAsker(), cfg); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// New reports each wrong stream limit, as the broker does.
func TestNew_Errors(t *testing.T) {
	t.Parallel()
	cfg := Config{StreamLimit: 0, StreamLimitPerUser: 0}
	s, err := New(noLog(), noAsker(), cfg)
	if err == nil {
		t.Fatal("got no error")
	}
	if s != nil {
		t.Error("got a service with the error")
	}
	for _, want := range []string{"total limit", "limit per key"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q doesn't name the %s", err, want)
		}
	}
}

// The broker New builds holds cfg's stream limits.
func TestNew_StreamLimits(t *testing.T) {
	t.Parallel()
	cfg := validConfig()
	cfg.StreamLimit, cfg.StreamLimitPerUser = 2, 1
	s, err := New(noLog(), noAsker(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	subscribe(t, s, "user", "session")
	if _, err := s.broker.Subscribe("user", "session"); !errors.Is(err, pubsub.ErrKeyLimit) {
		t.Errorf("a user's second stream: got %v, want ErrKeyLimit", err)
	}
	subscribe(t, s, "other", "session")
	if _, err := s.broker.Subscribe("third", "session"); !errors.Is(err, pubsub.ErrTotalLimit) {
		t.Errorf("the server's third stream: got %v, want ErrTotalLimit", err)
	}
}

// Close ends every stream, and refuses new ones.
func TestService_Close(t *testing.T) {
	t.Parallel()
	s := newService(t)
	sub := subscribe(t, s, "user", "session")

	s.Close()

	assertClosed(t, sub, "the stream")
	if _, err := s.broker.Subscribe("user", "session"); !errors.Is(err, pubsub.ErrClosed) {
		t.Errorf("Subscribe after Close: got %v, want ErrClosed", err)
	}
}

// publishers stands in for identity and lcards: it publishes their events.
type publishers struct{}

func (publishers) Publishes() []dispatch.Event {
	return []dispatch.Event{
		dispatch.EventOf[identity.SessionDeleted](),
		dispatch.EventOf[lcards.CardCreated](),
		dispatch.EventOf[lcards.CardUpdated](),
		dispatch.EventOf[lcards.CardDeleted](),
	}
}

// checkedDispatcher returns a dispatcher on which publishers publish and s
// subscribes, checked.
func checkedDispatcher(t *testing.T, s *Service) *dispatch.Dispatcher {
	t.Helper()
	d := dispatch.New(slog.New(slog.DiscardHandler))
	d.RegisterEvents(publishers{})
	d.RegisterSubscriptions(s)
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	return d
}

// A deleted session ends that session's subscriptions, after
// session.ended, as New encoded it: an ID, then empty data. Another
// session's of the same user stay open.
func TestService_Subscribes_SessionDeleted(t *testing.T) {
	t.Parallel()
	s := newService(t)
	d := checkedDispatcher(t, s)
	deleted, other := subscribe(t, s, "user", "deleted"), subscribe(t, s, "user", "other")

	d.Publish(t.Context(), identity.SessionDeleted{UserID: "user", SessionID: "deleted"})

	select {
	case e := <-deleted.Events():
		id, rest, _ := strings.Cut(string(e), "\n")
		if !strings.HasPrefix(id, "id: ") || len(id) == len("id: ") {
			t.Errorf("session.ended: got %q, want an ID first", e)
		}
		if want := "event: session.ended\ndata: {}\n\n"; rest != want {
			t.Errorf("session.ended: got %q, want %q after its ID", rest, want)
		}
	default:
		t.Error("the deleted session's subscription got no session.ended")
	}
	assertClosed(t, deleted, "the deleted session's subscription")
	assertOpen(t, other, "another session's subscription")
}

// Each card event reaches its owner's streams as a stream event, and no
// other user's.
func TestService_Subscribes_Cards(t *testing.T) {
	t.Parallel()
	s := newService(t)
	d := checkedDispatcher(t, s)
	owners, other := subscribe(t, s, "owner", "session"), subscribe(t, s, "other", "session")

	for name, event := range map[string]dispatch.Keyed{
		"card.created": lcards.CardCreated{ID: "card", OwnerID: "owner"},
		"card.updated": lcards.CardUpdated{ID: "card", OwnerID: "owner"},
		"card.deleted": lcards.CardDeleted{ID: "card", OwnerID: "owner"},
	} {
		d.Publish(t.Context(), event)
		select {
		case e := <-owners.Events():
			if !strings.Contains(string(e), "\nevent: "+name+"\n") {
				t.Errorf("%s: got %q", name, e)
			}
		default:
			t.Errorf("%s: the owner's stream got no event", name)
		}
	}
	assertOpen(t, other, "another user's stream")
}
