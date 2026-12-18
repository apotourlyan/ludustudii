//go:build unit

package lcards_test

import (
	"context"
	"fmt"
	"testing"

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
