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
	cfg := events.Config{WriteTimeout: 0, HeartbeatInterval: -time.Second, RetryDelay: -time.Second, StreamLimitPerUser: 0}
	_, err := events.New(pubsub.NewBroker(1), cfg)
	if err == nil {
		t.Fatal("got no error")
	}
	for _, want := range []string{"write timeout", "heartbeat interval", "retry delay", "stream limit"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q doesn't name the %s", err, want)
		}
	}
}
