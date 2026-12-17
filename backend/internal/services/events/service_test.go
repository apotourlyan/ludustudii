//go:build unit

package events

import (
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

func validConfig() Config {
	return Config{
		StreamLimit:        2000,
		StreamLimitPerUser: 8,
	}
}

func newService(t *testing.T) *Service {
	t.Helper()
	s, err := New(validConfig())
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

func TestNew(t *testing.T) {
	t.Parallel()
	cfg := validConfig()
	if _, err := New(cfg); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// New reports each wrong stream limit, as the broker does.
func TestNew_Errors(t *testing.T) {
	t.Parallel()
	cfg := Config{StreamLimit: 0, StreamLimitPerUser: 0}
	s, err := New(cfg)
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
	s, err := New(cfg)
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

// Publisher delivers an event to the user's streams, and no other user's.
func TestService_Publisher(t *testing.T) {
	t.Parallel()
	s := newService(t)
	sub, other := subscribe(t, s, "user", "session"), subscribe(t, s, "other", "session")

	s.Publisher().Publish("user", []byte("event"))

	select {
	case e := <-sub.Events():
		if string(e) != "event" {
			t.Errorf("got %q, want the event", e)
		}
	default:
		t.Error("the user's stream got no event")
	}
	assertOpen(t, other, "another user's stream")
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

// identityFacts stands in for identity: it publishes SessionDeleted.
type identityFacts struct{}

func (identityFacts) Publishes() []dispatch.Event {
	return []dispatch.Event{dispatch.EventOf[contract.SessionDeleted]()}
}

// The service's subscriptions pass the dispatcher's check against what
// identity publishes, and a deleted session ends that session's
// subscriptions, and not another session's of the same user.
func TestService_Subscribes(t *testing.T) {
	t.Parallel()
	s := newService(t)
	d := dispatch.New(slog.New(slog.DiscardHandler))
	d.RegisterEvents(identityFacts{})
	d.RegisterSubscriptions(s)
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	deleted, other := subscribe(t, s, "user", "deleted"), subscribe(t, s, "user", "other")

	d.Publish(t.Context(), contract.SessionDeleted{UserID: "user", SessionID: "deleted"})

	assertClosed(t, deleted, "the deleted session's subscription")
	assertOpen(t, other, "another session's subscription")
}
