//go:build unit

package events_test

import (
	"strings"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	"github.com/apotourlyan/ludustudii/internal/services/events"
	"github.com/apotourlyan/ludustudii/internal/services/events/domain"
)

func validConfig() events.Config {
	return events.Config{
		WriteTimeout:       10 * time.Second,
		HeartbeatInterval:  domain.HeartbeatInterval,
		RetryDelay:         domain.RetryDelay,
		StreamLimit:        2000,
		StreamLimitPerUser: 8,
	}
}

func TestNew(t *testing.T) {
	t.Parallel()
	cfg := validConfig()
	if _, err := events.New(pubsub.NewBroker(1), cfg); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg.RetryDelay = 0 // EventSource reconnects at once.
	if _, err := events.New(pubsub.NewBroker(1), cfg); err != nil {
		t.Fatalf("no retry delay: unexpected error: %v", err)
	}
}

func TestNew_Errors(t *testing.T) {
	t.Parallel()
	cfg := events.Config{WriteTimeout: 0, HeartbeatInterval: -time.Second, RetryDelay: -time.Second, StreamLimit: 0, StreamLimitPerUser: 0}
	_, err := events.New(pubsub.NewBroker(1), cfg)
	if err == nil {
		t.Fatal("got no error")
	}
	for _, want := range []string{"write timeout", "heartbeat interval", "retry delay", "stream limit must", "stream limit per user"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q doesn't name the %s", err, want)
		}
	}
}

// SessionDeleted ends the session's subscriptions, and not another
// session's of the same user.
func TestService_SessionDeleted(t *testing.T) {
	t.Parallel()
	b := pubsub.NewBroker(1)
	s, err := events.New(b, validConfig())
	if err != nil {
		t.Fatal(err)
	}
	limits := pubsub.Limits{Total: 8, PerKey: 8}
	deleted, err := b.Subscribe("user", "deleted", limits)
	if err != nil {
		t.Fatal(err)
	}
	other, err := b.Subscribe("user", "other", limits)
	if err != nil {
		t.Fatal(err)
	}

	s.SessionDeleted("user", "deleted")

	select {
	case _, open := <-deleted.Events():
		if open {
			t.Error("the deleted session's subscription got an event")
		}
	default:
		t.Error("the deleted session's subscription is open")
	}
	select {
	case <-other.Events():
		t.Error("another session's subscription closed")
	default:
	}
}
