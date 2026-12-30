//go:build unit

package dispatch

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// Questions of two types, and find's answer.
type (
	find       struct{ ID string }
	other      struct{}
	findAnswer struct{ Found string }
)

// answerLimit is long enough that no answer reaches it.
const answerLimit = time.Hour

func (find) DispatchKey() string  { return "test.find" }
func (other) DispatchKey() string { return "test.other" }

// answering returns an Answer to find that answers with found and the
// question's ID, or fails with err.
func answering(found string, err error) Answer {
	return Answering(func(_ context.Context, q find) (findAnswer, error) {
		if err != nil {
			return findAnswer{}, err
		}
		return findAnswer{Found: found + " " + q.ID}, nil
	}, answerLimit)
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

	got, err := d.Asker().Ask[find, findAnswer](t.Context(), find{ID: "1"})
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

	got, err := d.Asker().Ask[find, findAnswer](t.Context(), find{ID: "1"})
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
	d, logs := answered(t, Answering(func(context.Context, find) (findAnswer, error) { panic("boom") }, answerLimit))

	_, err := d.Asker().Ask[find, findAnswer](t.Context(), find{})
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

	got, err := d.Asker().Ask[*find, findAnswer](t.Context(), &find{ID: "1"})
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

// An answerer's context keeps the asker's values, and its end.
func TestAsk_KeepsCancellation(t *testing.T) {
	t.Parallel()
	var got context.Context
	d, _ := answered(t, Answering(func(ctx context.Context, _ find) (findAnswer, error) {
		got = ctx
		return findAnswer{}, ctx.Err()
	}, answerLimit))
	ctx, cancel := context.WithCancel(context.WithValue(t.Context(), ctxKey{}, "value"))
	cancel()

	_, err := d.Asker().Ask[find, findAnswer](ctx, find{})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error: got %v, want context.Canceled", err)
	}
	if !errors.Is(got.Err(), context.Canceled) {
		t.Errorf("the answerer's context: got %v, want it cancelled", got.Err())
	}
	if got.Value(ctxKey{}) != "value" {
		t.Error("the answerer's context lost the asker's values")
	}
}

// An answerer's context ends after the answer's limit, although the asker's
// has no end, and the asker gets the answerer's error.
func TestAsk_Limit(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		d, _ := answered(t, Answering(func(ctx context.Context, _ find) (findAnswer, error) {
			<-ctx.Done()
			return findAnswer{}, ctx.Err()
		}, time.Minute))

		start := time.Now()
		_, err := d.Asker().Ask[find, findAnswer](t.Context(), find{})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("error: got %v, want %v", err, context.DeadlineExceeded)
		}
		if elapsed := time.Since(start); elapsed != time.Minute {
			t.Errorf("took %v, want %v", elapsed, time.Minute)
		}
	})
}

// An answer's limit that isn't positive is a wiring mistake, and panics.
func TestAnswering_Panics(t *testing.T) {
	t.Parallel()
	for _, limit := range []time.Duration{0, -1} {
		assertPanics(t, "dispatch: Answering with a limit that isn't positive", func() {
			Answering(func(context.Context, find) (findAnswer, error) { return findAnswer{}, nil }, limit)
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
	}, answerLimit)})
	d.RegisterQuestions(asks{QuestionOf[find, findAnswer]()})
	assertPanics(t, "dispatch: Ask before Check", func() { _, _ = d.Asker().Ask[find, findAnswer](t.Context(), find{}) })

	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	assertPanics(t, "dispatch: Ask of test.other for an answer of dispatch.findAnswer, which no service declared it asks",
		func() { _, _ = d.Asker().Ask[other, findAnswer](t.Context(), other{}) })
	assertPanics(t, "dispatch: Ask of test.find for an answer of string, which no service declared it asks",
		func() { _, _ = d.Asker().Ask[find, string](t.Context(), find{}) })
}

// Asking through an Asker that Dispatcher.Asker didn't hand out, which has
// no dispatcher, is a wiring mistake, and panics.
func TestAsk_NotFromDispatcher(t *testing.T) {
	t.Parallel()
	const want = "dispatch: Ask on an Asker not made by Dispatcher.Asker"
	assertPanics(t, want, func() { _, _ = (&Asker{}).Ask[find, findAnswer](t.Context(), find{}) })
	assertPanics(t, want, func() { _, _ = (*Asker)(nil).Ask[find, findAnswer](t.Context(), find{}) })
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
				if got, err := d.Asker().Ask[find, findAnswer](t.Context(), find{ID: "1"}); err != nil || got.Found != "found 1" {
					t.Errorf("got %+v, %v", got, err)
				}
			}
		})
	}
	wg.Wait()
}
