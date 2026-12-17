//go:build unit

package dispatch

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Facts of two types, so delivery by type can be told apart.
type (
	created struct{ ID string }
	deleted struct{ ID string }
)

// publishes is a service that publishes events.
type publishes []Event

func (p publishes) Publishes() []Event { return p }

// subscribes is a service that subscribes with subs.
type subscribes []Subscription

func (s subscribes) Subscribes() []Subscription { return s }

// logBuffer is a log of JSON records that is safe for concurrent use.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// records returns every record logged so far, decoded.
func (b *logBuffer) records(t *testing.T) []map[string]any {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []map[string]any
	for line := range strings.Lines(b.buf.String()) {
		var r map[string]any
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		out = append(out, r)
	}
	return out
}

// newDispatcher returns a dispatcher logging JSON to the returned buffer.
func newDispatcher() (*Dispatcher, *logBuffer) {
	logs := &logBuffer{}
	return New(slog.New(slog.NewJSONHandler(logs, nil))), logs
}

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

// recording returns a subscription to E that appends name and the fact's
// ID to got, and returns err.
func recording[E interface{ id() string }](got *[]string, name string, err error) Subscription {
	return On(func(_ context.Context, e E) error {
		*got = append(*got, name+" "+e.id())
		return err
	})
}

func (c created) id() string { return c.ID }
func (d deleted) id() string { return d.ID }

// assertPanics fails the test unless f panics with want.
func assertPanics(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		t.Helper()
		if got := recover(); got != want {
			t.Errorf("panic: got %v, want %q", got, want)
		}
	}()
	f()
}

// A fact reaches the subscribers of its own type, in the order they were
// registered, over services and calls, and no subscriber of another type.
func TestPublish_DeliversByTypeInOrder(t *testing.T) {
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

// A declared fact without subscribers reaches none, and logs nothing.
func TestPublish_NoSubscribers(t *testing.T) {
	t.Parallel()
	d, logs := checked(t)
	before := len(logs.records(t))

	d.Publish(t.Context(), created{ID: "1"})

	if got := len(logs.records(t)); got != before {
		t.Errorf("logged %d records publishing to no one", got-before)
	}
}

// A subscriber's error is logged at error with the fact's type and the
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
		"level": "ERROR", "msg": "Subscriber failed", "fact": "kit/dispatch.created",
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
		"level": "ERROR", "msg": "Subscriber panicked", "fact": "kit/dispatch.created", "panic": "boom",
	} {
		if r[key] != want {
			t.Errorf("%s: got %v, want %q", key, r[key], want)
		}
	}
	if stack, _ := r["stack"].(string); !strings.Contains(stack, "dispatch.TestPublish_PanicIsolated") {
		t.Errorf("stack: got %q, want the subscriber's", stack)
	}
}

type ctxKey struct{}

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

// Check fails for each fact subscribed to that no service publishes,
// naming the fact and its subscribers, and doesn't seal the dispatcher.
func TestCheck_SubscriptionWithoutPublisher(t *testing.T) {
	t.Parallel()
	d, logs := newDispatcher()
	d.RegisterSubscriptions(subscribes{
		On(func(context.Context, created) error { return nil }),
		On(func(context.Context, deleted) error { return nil }),
	})

	err := d.Check()
	if err == nil {
		t.Fatal("got no error")
	}
	for _, want := range []string{
		"fact kit/dispatch.created is subscribed to by dispatch, and no service publishes it",
		"fact kit/dispatch.deleted is subscribed to by dispatch, and no service publishes it",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q doesn't contain %q", err, want)
		}
	}
	if got := logs.records(t); len(got) != 0 {
		t.Errorf("a failed check logged %v", got)
	}
	assertPanics(t, "dispatch: Publish before Check", func() { d.Publish(t.Context(), created{}) })

	d.RegisterEvents(publishes{EventOf[created](), EventOf[deleted]()})
	if err := d.Check(); err != nil {
		t.Errorf("once published: %v", err)
	}
}

// A checked dispatcher is sealed: registering anything panics.
func TestCheck_Seals(t *testing.T) {
	t.Parallel()
	d, _ := checked(t)
	assertPanics(t, "dispatch: RegisterEvents after Check", func() {
		d.RegisterEvents(publishes{EventOf[created]()})
	})
	assertPanics(t, "dispatch: RegisterSubscriptions after Check", func() {
		d.RegisterSubscriptions(subscribes{})
	})
}

// Check logs the graph once, at info: each fact published, by its
// publishers, with its subscribers in order, none included.
func TestCheck_LogsGraph(t *testing.T) {
	t.Parallel()
	_, logs := checked(t,
		On(func(context.Context, created) error { return nil }),
		On(func(context.Context, created) error { return nil }),
	)

	records := logs.records(t)
	if len(records) != 1 {
		t.Fatalf("got %d records, want 1", len(records))
	}
	r := records[0]
	if r["level"] != "INFO" || r["msg"] != "Service interactions checked" {
		t.Errorf("record: got %v %v", r["level"], r["msg"])
	}
	got, err := json.Marshal(r["facts"], json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"kit/dispatch.created":{"published_by":["dispatch"],"subscribed_by":["dispatch","dispatch"]},` +
		`"kit/dispatch.deleted":{"published_by":["dispatch"],"subscribed_by":[]}}`
	if string(got) != want {
		t.Errorf("facts:\n got %s\nwant %s", got, want)
	}
}

// Publishing before Check, or a fact no service declared, is a wiring
// mistake, and panics.
func TestPublish_Panics(t *testing.T) {
	t.Parallel()
	d, _ := newDispatcher()
	d.RegisterEvents(publishes{EventOf[created]()})
	assertPanics(t, "dispatch: Publish before Check", func() { d.Publish(t.Context(), created{}) })

	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	assertPanics(t, "dispatch: Publish of kit/dispatch.deleted, which no service declared it publishes", func() {
		d.Publish(t.Context(), deleted{})
	})
	assertPanics(t, "dispatch: Publish of *dispatch.created, which no service declared it publishes", func() {
		d.Publish(t.Context(), &created{})
	})
	assertPanics(t, "dispatch: Publish of nil, which no service declared it publishes", func() {
		d.Publish(t.Context(), nil)
	})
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

// A service is named by the last element of its type's package path,
// through pointers.
func TestServiceName(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		v    any
		want string
	}{
		{&http.Server{}, "http"},
		{http.Server{}, "http"},
		{publishes{}, "dispatch"},
		{struct{}{}, "struct {}"},
	} {
		if got := serviceName(tt.v); got != tt.want {
			t.Errorf("%T: got %q, want %q", tt.v, got, tt.want)
		}
	}
}
