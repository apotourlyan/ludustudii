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

// Events of two types, so delivery by key can be told apart.
type (
	created struct{ ID string }
	deleted struct{ ID string }
)

func (created) DispatchKey() string { return "test.created" }
func (deleted) DispatchKey() string { return "test.deleted" }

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

// Check fails for each event subscribed to that no service publishes,
// naming the event and its subscribers, and doesn't seal the dispatcher.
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
		"event test.created is subscribed to by dispatch, and no service publishes it",
		"event test.deleted is subscribed to by dispatch, and no service publishes it",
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

// createdAgain is a type of its own under created's key.
type createdAgain struct{}

func (createdAgain) DispatchKey() string { return "test.created" }

// Check fails for a key claimed again, as an event, as a question or as
// both, by another service or the same one, with the same type or another,
// naming the key and each claimant, and doesn't seal the dispatcher.
func TestCheck_KeyClaimedTwice(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name     string
		register func(d *Dispatcher)
		want     string
	}{
		{"published by two services", func(d *Dispatcher) {
			d.RegisterEvents(publishes{EventOf[created]()}, publishes{EventOf[created]()})
		}, "dispatch: event test.created is published by dispatch, and again by dispatch"},
		{"published twice in one declaration", func(d *Dispatcher) {
			d.RegisterEvents(publishes{EventOf[created](), EventOf[created]()})
		}, "dispatch: event test.created is published by dispatch, and again by dispatch"},
		{"answered by two services", func(d *Dispatcher) {
			d.RegisterAnswers(answers{answering("first", nil)}, answers{answering("second", nil)})
		}, "dispatch: question test.find is answered by dispatch, and again by dispatch"},
		{"an event and a question of one type", func(d *Dispatcher) {
			d.RegisterEvents(publishes{EventOf[created]()})
			d.RegisterAnswers(answers{Answering(func(context.Context, created) (findAnswer, error) {
				return findAnswer{}, nil
			})})
		}, "dispatch: key test.created is published by dispatch as an event, and answered by dispatch as a question"},
		{"an event and a question of another type", func(d *Dispatcher) {
			d.RegisterEvents(publishes{EventOf[created]()})
			d.RegisterAnswers(answers{Answering(func(context.Context, createdAgain) (findAnswer, error) {
				return findAnswer{}, nil
			})})
		}, "dispatch: key test.created is published by dispatch as an event, and answered by dispatch as a question"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d, logs := newDispatcher()
			tt.register(d)

			if err := d.Check(); err == nil || err.Error() != tt.want {
				t.Errorf("got %v, want %q", err, tt.want)
			}
			if got := logs.records(t); len(got) != 0 {
				t.Errorf("a failed check logged %v", got)
			}
			assertPanics(t, "dispatch: Publish before Check", func() { d.Publish(t.Context(), created{}) })
		})
	}
}

// findAgain is a type of its own under find's key.
type findAgain struct{}

func (findAgain) DispatchKey() string { return "test.find" }

// Check fails for a subscription or a question whose key has no owner of
// its kind, or whose type isn't the owner's, naming the key, the services
// and the types.
func TestCheck_Owners(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name     string
		register func(d *Dispatcher)
		want     string
	}{
		{"a subscription to a question", func(d *Dispatcher) {
			d.RegisterAnswers(answers{Answering(func(context.Context, createdAgain) (findAnswer, error) {
				return findAnswer{}, nil
			})})
			d.RegisterSubscriptions(subscribes{On(func(context.Context, created) error { return nil })})
		}, "dispatch: event test.created is subscribed to by dispatch, and no service publishes it"},
		{"a subscription of another type", func(d *Dispatcher) {
			d.RegisterEvents(publishes{EventOf[created]()})
			d.RegisterSubscriptions(subscribes{On(func(context.Context, createdAgain) error { return nil })})
		}, "dispatch: event test.created is subscribed to by dispatch as dispatch.createdAgain, " +
			"and published by dispatch as dispatch.created"},
		{"a question of an event", func(d *Dispatcher) {
			d.RegisterEvents(publishes{EventOf[created]()})
			d.RegisterQuestions(asks{QuestionOf[createdAgain, findAnswer]()})
		}, "dispatch: question test.created is asked by dispatch, and no service answers it"},
		{"a question of another type", func(d *Dispatcher) {
			d.RegisterAnswers(answers{answering("found", nil)})
			d.RegisterQuestions(asks{QuestionOf[findAgain, findAnswer]()})
		}, "dispatch: question test.find is asked by dispatch as dispatch.findAgain, and answered by dispatch as dispatch.find"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d, logs := newDispatcher()
			tt.register(d)

			if err := d.Check(); err == nil || err.Error() != tt.want {
				t.Errorf("got %v, want %q", err, tt.want)
			}
			if got := logs.records(t); len(got) != 0 {
				t.Errorf("a failed check logged %v", got)
			}
		})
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
	assertPanics(t, "dispatch: RegisterAnswers after Check", func() {
		d.RegisterAnswers(answers{})
	})
	assertPanics(t, "dispatch: RegisterQuestions after Check", func() {
		d.RegisterQuestions(asks{})
	})
}

// Check logs the graph once, at info: each event published, by its
// publishers, with its subscribers in order, none included, and each
// question answered, by its answerer, with its askers, none included.
func TestCheck_LogsGraph(t *testing.T) {
	t.Parallel()
	d, logs := newDispatcher()
	d.RegisterEvents(publishes{EventOf[created](), EventOf[deleted]()})
	d.RegisterSubscriptions(subscribes{
		On(func(context.Context, created) error { return nil }),
		On(func(context.Context, created) error { return nil }),
	})
	d.RegisterAnswers(answers{answering("found", nil), Answering(func(context.Context, other) (findAnswer, error) {
		return findAnswer{}, nil
	})})
	d.RegisterQuestions(asks{QuestionOf[find, findAnswer]()})
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}

	records := logs.records(t)
	if len(records) != 1 {
		t.Fatalf("got %d records, want 1", len(records))
	}
	r := records[0]
	if r["level"] != "INFO" || r["msg"] != "Service interactions checked" {
		t.Errorf("record: got %v %v", r["level"], r["msg"])
	}
	got, err := json.Marshal(r["events"], json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"test.created":{"published_by":["dispatch"],"subscribed_by":["dispatch","dispatch"]},` +
		`"test.deleted":{"published_by":["dispatch"],"subscribed_by":[]}}`
	if string(got) != want {
		t.Errorf("events:\n got %s\nwant %s", got, want)
	}
	got, err = json.Marshal(r["questions"], json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	want = `{"test.find":{"answered_by":["dispatch"],"asked_by":["dispatch"]},` +
		`"test.other":{"answered_by":["dispatch"],"asked_by":[]}}`
	if string(got) != want {
		t.Errorf("questions:\n got %s\nwant %s", got, want)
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

// Questions of two types, and find's answer.
type (
	find       struct{ ID string }
	other      struct{}
	findAnswer struct{ Found string }
)

func (find) DispatchKey() string  { return "test.find" }
func (other) DispatchKey() string { return "test.other" }

// answers is a service that answers with its answers.
type answers []Answer

func (a answers) Answers() []Answer { return a }

// asks is a service that asks its questions.
type asks []Question

func (a asks) Asks() []Question { return a }

// answering returns an Answer to find that answers with found and the
// question's ID, or fails with err.
func answering(found string, err error) Answer {
	return Answering(func(_ context.Context, q find) (findAnswer, error) {
		if err != nil {
			return findAnswer{}, err
		}
		return findAnswer{Found: found + " " + q.ID}, nil
	})
}

// answered returns a dispatcher on which a answers find, which is asked,
// checked, and its log.
func answered(t *testing.T, a Answer) (*Dispatcher, *logBuffer) {
	t.Helper()
	d, logs := newDispatcher()
	d.RegisterAnswers(answers{a})
	d.RegisterQuestions(asks{QuestionOf[find, findAnswer]()})
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	return d, logs
}

// Ask returns the one answerer's answer to the question.
func TestAsk_Answer(t *testing.T) {
	t.Parallel()
	d, _ := answered(t, answering("found", nil))

	got, err := Ask[find, findAnswer](t.Context(), d, find{ID: "1"})
	if err != nil {
		t.Fatal(err)
	}
	if want := (findAnswer{Found: "found 1"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// Ask returns the answerer's error as it is, with a zero answer, and logs
// nothing: the asker handles it.
func TestAsk_Error(t *testing.T) {
	t.Parallel()
	errBroken := errors.New("broken")
	d, logs := answered(t, answering("found", errBroken))
	before := len(logs.records(t))

	got, err := Ask[find, findAnswer](t.Context(), d, find{ID: "1"})
	if !errors.Is(err, errBroken) {
		t.Errorf("error: got %v, want %v", err, errBroken)
	}
	if got != (findAnswer{}) {
		t.Errorf("answer: got %+v, want none", got)
	}
	if n := len(logs.records(t)) - before; n != 0 {
		t.Errorf("logged %d records", n)
	}
}

// An answerer's panic is recovered, logged at error with its stack, and
// returned to the asker as an error.
func TestAsk_Panic(t *testing.T) {
	t.Parallel()
	d, logs := answered(t, Answering(func(context.Context, find) (findAnswer, error) { panic("boom") }))

	_, err := Ask[find, findAnswer](t.Context(), d, find{})
	if err == nil || err.Error() != "dispatch: answerer dispatch of test.find panicked: boom" {
		t.Errorf("error: got %v", err)
	}
	r := logs.records(t)[len(logs.records(t))-1]
	for key, want := range map[string]string{
		"level": "ERROR", "msg": "Answerer panicked", "question": "test.find",
		"answerer": "dispatch", "panic": "boom",
	} {
		if r[key] != want {
			t.Errorf("%s: got %v, want %q", key, r[key], want)
		}
	}
	if stack, _ := r["stack"].(string); !strings.Contains(stack, "dispatch.TestAsk_Panic") {
		t.Errorf("stack: got %q, want the answerer's", stack)
	}
}

// A pointer to a question has the question's key, so Ask asks its
// answerer, which fails its type assertion: the panic is logged and
// returned as an error, with a zero answer.
func TestAsk_Pointer(t *testing.T) {
	t.Parallel()
	d, logs := answered(t, answering("found", nil))

	got, err := Ask[*find, findAnswer](t.Context(), d, &find{ID: "1"})
	if want := "dispatch: answerer dispatch of test.find panicked: interface conversion"; err == nil ||
		!strings.HasPrefix(err.Error(), want) {
		t.Errorf("error: got %v, want it to start with %q", err, want)
	}
	if got != (findAnswer{}) {
		t.Errorf("answer: got %+v, want none", got)
	}
	r := logs.records(t)[len(logs.records(t))-1]
	if r["msg"] != "Answerer panicked" || r["question"] != "test.find" {
		t.Errorf("record: got %v %v", r["msg"], r["question"])
	}
}

// An answerer gets the asker's context without its cancellation.
func TestAsk_DropsCancellation(t *testing.T) {
	t.Parallel()
	var got context.Context
	d, _ := answered(t, Answering(func(ctx context.Context, _ find) (findAnswer, error) {
		got = ctx
		return findAnswer{}, nil
	}))
	ctx, cancel := context.WithCancel(context.WithValue(t.Context(), ctxKey{}, "value"))
	cancel()

	if _, err := Ask[find, findAnswer](ctx, d, find{}); err != nil {
		t.Fatal(err)
	}
	if got.Done() != nil || got.Err() != nil {
		t.Error("the answerer's context can be cancelled")
	}
	if got.Value(ctxKey{}) != "value" {
		t.Error("the answerer's context lost the asker's values")
	}
}

// Check fails for a question asked that no service answers, and one
// answered with another answer than its askers expect, naming each.
func TestCheck_Questions(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name    string
		answers answers
		asks    asks
		want    string
	}{
		{
			"no answerer", nil,
			asks{QuestionOf[find, findAnswer]()},
			"dispatch: question test.find is asked by dispatch, and no service answers it",
		},
		{
			"another answer",
			answers{answering("found", nil)},
			asks{QuestionOf[find, string]()},
			"dispatch: question test.find is asked by dispatch for an answer of string, and answered with dispatch.findAnswer",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d, logs := newDispatcher()
			d.RegisterAnswers(tt.answers)
			d.RegisterQuestions(tt.asks)

			err := d.Check()
			if err == nil || err.Error() != tt.want {
				t.Errorf("got %v, want %q", err, tt.want)
			}
			if got := logs.records(t); len(got) != 0 {
				t.Errorf("a failed check logged %v", got)
			}
		})
	}
}

// Asking before Check, or a question no service declared it asks, or with
// another answer than declared, is a wiring mistake, and panics.
func TestAsk_Panics(t *testing.T) {
	t.Parallel()
	d, _ := newDispatcher()
	d.RegisterAnswers(answers{answering("found", nil), Answering(func(context.Context, other) (findAnswer, error) {
		return findAnswer{}, nil
	})})
	d.RegisterQuestions(asks{QuestionOf[find, findAnswer]()})
	assertPanics(t, "dispatch: Ask before Check", func() { _, _ = Ask[find, findAnswer](t.Context(), d, find{}) })

	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	assertPanics(t, "dispatch: Ask of test.other for an answer of dispatch.findAnswer, which no service declared it asks",
		func() { _, _ = Ask[other, findAnswer](t.Context(), d, other{}) })
	assertPanics(t, "dispatch: Ask of test.find for an answer of string, which no service declared it asks",
		func() { _, _ = Ask[find, string](t.Context(), d, find{}) })
}

// Once checked, the dispatcher answers from many goroutines at once: run
// with -race, which make be-test-unit does.
func TestAsk_Concurrent(t *testing.T) {
	t.Parallel()
	d, _ := answered(t, answering("found", nil))

	const goroutines, each = 8, 100
	var wg sync.WaitGroup
	for range goroutines {
		wg.Go(func() {
			for range each {
				if got, err := Ask[find, findAnswer](t.Context(), d, find{ID: "1"}); err != nil || got.Found != "found 1" {
					t.Errorf("got %+v, %v", got, err)
				}
			}
		})
	}
	wg.Wait()
}

// An event prints as its key, and a question as its key and its answer's
// type.
func TestString(t *testing.T) {
	t.Parallel()
	if got, want := EventOf[created]().String(), "test.created"; got != want {
		t.Errorf("event: got %q, want %q", got, want)
	}
	if got, want := QuestionOf[find, findAnswer]().String(), "test.find, answered with dispatch.findAnswer"; got != want {
		t.Errorf("question: got %q, want %q", got, want)
	}
}
