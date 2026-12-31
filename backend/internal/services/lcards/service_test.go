//go:build unit

package lcards_test

import (
	"context"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/jobs"
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/services/lcards"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/contract"
)

// noEvents is a publisher that drops every event.
type noEvents struct{}

func (noEvents) Publish(context.Context, dispatch.Keyed) {}

// A nil publisher is a wiring error, so New panics.
func TestNew_NilPublisher(t *testing.T) {
	t.Parallel()
	defer func() {
		if got, want := recover(), "lcards.New: events is nil"; got != want {
			t.Errorf("panic: got %v, want %q", got, want)
		}
	}()
	lcards.New(nil, nil)
	t.Error("New returned with a nil publisher")
}

// The service declares the events it publishes: a card's creation, update
// and deletion.
func TestService_Publishes(t *testing.T) {
	t.Parallel()
	want := []dispatch.Event{
		dispatch.EventOf[contract.CardCreated](),
		dispatch.EventOf[contract.CardUpdated](),
		dispatch.EventOf[contract.CardDeleted](),
	}
	if got := lcards.New(nil, noEvents{}).Publishes(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// The service declares the removal of cards deleted long ago as an hourly
// job, which the jobs runner accepts.
func TestService_PeriodicJobs(t *testing.T) {
	t.Parallel()

	periodic := lcards.New(nil, noEvents{}).PeriodicJobs()
	if len(periodic) != 1 {
		t.Fatalf("jobs: got %d, want 1", len(periodic))
	}
	p := periodic[0]
	if p.Name != "lcards.remove_deleted_cards" {
		t.Errorf("name: got %q, want %q", p.Name, "lcards.remove_deleted_cards")
	}
	if p.Interval != time.Hour {
		t.Errorf("interval: got %v, want %v", p.Interval, time.Hour)
	}
	if _, err := jobs.NewRunner(slog.New(slog.DiscardHandler), periodic, jobs.Config{RunTimeout: time.Minute}); err != nil {
		t.Errorf("new runner: %v", err)
	}
}
