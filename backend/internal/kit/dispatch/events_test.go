//go:build unit

package dispatch

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Events of two types, so delivery by key can be told apart.
type (
	created struct{ ID string }
	deleted struct{ ID string }
)

func (created) DispatchKey() string { return "test.created" }
func (deleted) DispatchKey() string { return "test.deleted" }

// checked returns a dispatcher on which created and deleted are published
// and subs subscribe, checked, and its log.
func checked(t *testing.T, subs ...Subscription) (*Dispatcher, *logBuffer) {
	t.Helper()
	d, logs := newDispatcher()
	d.RegisterEvents(publishes{EventOf[created](), EventOf[deleted]()})
	d.RegisterSubscriptions(subscribes(subs))
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	return d, logs
}

// recording returns a subscription to E that appends name and the event's
// ID to got, and returns err.
func recording[E interface {
	Keyed
	id() string
}](got *[]string, name string, err error) Subscription {
	return On(func(_ context.Context, e E) error {
		*got = append(*got, name+" "+e.id())
		return err
	})
}

func (c created) id() string { return c.ID }
func (d deleted) id() string { return d.ID }

// An event reaches the subscribers of its key, in the order they were
// registered, over services and calls, and no subscriber of another key.
func TestPublish_DeliversByKeyInOrder(t *testing.T) {
	t.Parallel()
	var got []string
	d, _ := newDispatcher()
	d.RegisterEvents(publishes{EventOf[created](), EventOf[deleted]()})
	d.RegisterSubscriptions(
		subscribes{recording[created](&got, "first", nil), recording[deleted](&got, "deletions", nil)},
		subscribes{recording[created](&got, "second", nil)},
	)
	d.RegisterSubscriptions(subscribes{recording[created](&got, "third", nil)})
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}

	d.Publish(t.Context(), created{ID: "1"})
	d.Publish(t.Context(), deleted{ID: "2"})

	if want := []string{"first 1", "second 1", "third 1", "deletions 2"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A declared event without subscribers reaches none, and logs nothing.
func TestPublish_NoSubscribers(t *testing.T) {
	t.Parallel()
	d, logs := checked(t)
	before := len(logs.records(t))

	d.Publish(t.Context(), created{ID: "1"})

	if got := len(logs.records(t)); got != before {
		t.Errorf("logged %d records publishing to no one", got-before)
	}
}

// A subscriber's error is logged at error with the event's key and the
// subscriber, and the subscribers after it still run.
func TestPublish_ErrorIsolated(t *testing.T) {
	t.Parallel()
	var got []string
	d, logs := checked(t,
		recording[created](&got, "failing", errors.New("broken")),
		recording[created](&got, "next", nil),
	)

	d.Publish(t.Context(), created{ID: "1"})

	if want := []string{"failing 1", "next 1"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	r := logs.records(t)[len(logs.records(t))-1]
	for key, want := range map[string]string{
		"level": "ERROR", "msg": "Subscriber failed", "event": "test.created",
		"subscriber": "dispatch", "error": "broken",
	} {
		if r[key] != want {
			t.Errorf("%s: got %v, want %q", key, r[key], want)
		}
	}
}

// A subscriber's panic is recovered and logged at error with its stack,
// and the subscribers after it still run.
func TestPublish_PanicIsolated(t *testing.T) {
	t.Parallel()
	var got []string
	d, logs := checked(t,
		On(func(context.Context, created) error { panic("boom") }),
		recording[created](&got, "next", nil),
	)

	d.Publish(t.Context(), created{ID: "1"})

	if want := []string{"next 1"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	r := logs.records(t)[len(logs.records(t))-1]
	for key, want := range map[string]string{
		"level": "ERROR", "msg": "Subscriber panicked", "event": "test.created", "panic": "boom",
	} {
		if r[key] != want {
			t.Errorf("%s: got %v, want %q", key, r[key], want)
		}
	}
	if stack, _ := r["stack"].(string); !strings.Contains(stack, "dispatch.TestPublish_PanicIsolated") {
		t.Errorf("stack: got %q, want the subscriber's", stack)
	}
}

// A subscriber gets the publisher's context without its cancellation: a
// cancelled request's values, never its end.
func TestPublish_DropsCancellation(t *testing.T) {
	t.Parallel()
	var got context.Context
	d, _ := checked(t, On(func(ctx context.Context, _ created) error {
		got = ctx
		return nil
	}))
	ctx, cancel := context.WithCancel(context.WithValue(t.Context(), ctxKey{}, "value"))
	cancel()

	d.Publish(ctx, created{})

	if got.Done() != nil || got.Err() != nil {
		t.Error("the subscriber's context can be cancelled")
	}
	if got.Value(ctxKey{}) != "value" {
		t.Error("the subscriber's context lost the publisher's values")
	}
}

// Publishing before Check, a nil event, or an event no service declared,
// is a wiring mistake, and panics.
func TestPublish_Panics(t *testing.T) {
	t.Parallel()
	d, _ := newDispatcher()
	d.RegisterEvents(publishes{EventOf[created]()})
	assertPanics(t, "dispatch: Publish before Check", func() { d.Publish(t.Context(), created{}) })

	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	assertPanics(t, "dispatch: Publish of test.deleted, which no service declared it publishes", func() {
		d.Publish(t.Context(), deleted{})
	})
	assertPanics(t, "dispatch: Publish of nil", func() { d.Publish(t.Context(), nil) })
}

// A pointer to an event has the event's key, so Publish delivers it to the
// event's subscribers, and each fails its type assertion: the panic is
// logged, and the subscribers after it still run.
func TestPublish_Pointer(t *testing.T) {
	t.Parallel()
	var got []string
	d, logs := checked(t, recording[created](&got, "first", nil), recording[created](&got, "second", nil))
	before := len(logs.records(t))

	d.Publish(t.Context(), &created{ID: "1"})

	if len(got) != 0 {
		t.Errorf("got %q, want no event handled", got)
	}
	records := logs.records(t)[before:]
	if len(records) != 2 {
		t.Fatalf("got %d records, want one for each subscriber", len(records))
	}
	for _, r := range records {
		if r["msg"] != "Subscriber panicked" || r["event"] != "test.created" {
			t.Errorf("record: got %v %v", r["msg"], r["event"])
		}
		if p, _ := r["panic"].(string); !strings.Contains(p, "interface conversion") {
			t.Errorf("panic: got %q, want the failed assertion", p)
		}
	}
}

// Once checked, the dispatcher publishes from many goroutines at once:
// run with -race, which make be-test-unit does.
func TestPublish_Concurrent(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	count := 0
	d, _ := checked(t, On(func(context.Context, created) error {
		mu.Lock()
		defer mu.Unlock()
		count++
		return nil
	}))

	const goroutines, each = 8, 100
	var wg sync.WaitGroup
	for range goroutines {
		wg.Go(func() {
			for range each {
				d.Publish(t.Context(), created{})
			}
		})
	}
	wg.Wait()

	if count != goroutines*each {
		t.Errorf("delivered %d, want %d", count, goroutines*each)
	}
}
