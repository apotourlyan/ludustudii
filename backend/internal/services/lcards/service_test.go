//go:build unit

package lcards_test

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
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

func validConfig() lcards.Config {
	return lcards.Config{OperationTimeout: time.Minute}
}

func newService(t *testing.T) *lcards.Service {
	t.Helper()
	s, err := lcards.New(nil, noEvents{}, validConfig())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// New reports an operation timeout that isn't positive, which no question
// could be answered within.
func TestNew_OperationTimeout(t *testing.T) {
	t.Parallel()
	for _, timeout := range []time.Duration{0, -time.Second} {
		s, err := lcards.New(nil, noEvents{}, lcards.Config{OperationTimeout: timeout})
		if err == nil || !strings.Contains(err.Error(), "operation timeout") {
			t.Errorf("timeout %v: got error %v, want one that names the operation timeout", timeout, err)
		}
		if s != nil {
			t.Errorf("timeout %v: got a service with the error", timeout)
		}
	}
}

// A nil publisher is a wiring error, so New panics.
func TestNew_NilPublisher(t *testing.T) {
	t.Parallel()
	defer func() {
		if got, want := recover(), "lcards.New: events is nil"; got != want {
			t.Errorf("panic: got %v, want %q", got, want)
		}
	}()
	_, _ = lcards.New(nil, nil, validConfig())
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
	if got := newService(t).Publishes(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// The service declares the questions it answers: LatestChange, so a
// dispatcher on which it's asked checks.
func TestService_Answers(t *testing.T) {
	t.Parallel()
	d := dispatch.New(slog.New(slog.DiscardHandler))
	d.RegisterAnswers(newService(t))
	d.RegisterQuestions(changeQuestions{})
	if err := d.Check(); err != nil {
		t.Error(err)
	}
}

// changeQuestions asks for the latest change.
type changeQuestions struct{}

func (changeQuestions) Asks() []dispatch.Question {
	return []dispatch.Question{dispatch.QuestionOf[contract.LatestChange, contract.LatestChangeAnswer]()}
}

// The service declares the removal of cards deleted long ago as an hourly
// job, which the jobs runner accepts.
func TestService_PeriodicJobs(t *testing.T) {
	t.Parallel()

	periodic := newService(t).PeriodicJobs()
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
