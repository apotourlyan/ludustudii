//go:build unit

package dispatch

import (
	"context"
	"encoding/json/v2"
	"strings"
	"testing"
)

// publishes is a service that publishes events.
type publishes []Event

func (p publishes) Publishes() []Event { return p }

// subscribes is a service that subscribes with subs.
type subscribes []Subscription

func (s subscribes) Subscribes() []Subscription { return s }

// Check fails for each event subscribed to that no service publishes,
// naming the event and its subscribers, and leaves the dispatcher
// unchecked.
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
// naming the key and each claimant, and leaves the dispatcher unchecked.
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
			}, answerLimit)})
		}, "dispatch: key test.created is published by dispatch as an event, and answered by dispatch as a question"},
		{"an event and a question of another type", func(d *Dispatcher) {
			d.RegisterEvents(publishes{EventOf[created]()})
			d.RegisterAnswers(answers{Answering(func(context.Context, createdAgain) (findAnswer, error) {
				return findAnswer{}, nil
			}, answerLimit)})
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
			}, answerLimit)})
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

// Once Check has passed, registering anything panics.
func TestCheck_RegisteringAfterPanics(t *testing.T) {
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
	}, answerLimit)})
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

// answers is a service that answers with its answers.
type answers []Answer

func (a answers) Answers() []Answer { return a }

// asks is a service that asks its questions.
type asks []Question

func (a asks) Asks() []Question { return a }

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
