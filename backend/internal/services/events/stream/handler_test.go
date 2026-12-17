//go:build unit

package stream

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	"github.com/apotourlyan/ludustudii/internal/kit/sse"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

const (
	userID    = "019a0000-0000-7000-8000-000000000001"
	sessionID = "019a0000-0000-7000-8000-000000000002"
	// wait bounds every wait for the handler, so a test that would hang
	// fails instead.
	wait = 5 * time.Second
)

var testOptions = sse.Options{Retry: 3 * time.Second, Heartbeat: time.Hour, WriteTimeout: time.Minute}

// recordingBroker is a broker that records whom it's asked to subscribe,
// and fails every subscription with err when it's set.
type recordingBroker struct {
	*pubsub.Broker
	err error

	mu     sync.Mutex
	keys   []string
	groups []string
}

// newBroker returns a recording broker with limits of total streams for
// the whole server and perUser per user.
func newBroker(t *testing.T, total, perUser int) *recordingBroker {
	t.Helper()
	b, err := pubsub.NewBroker(pubsub.Options{Buffer: 4, Total: total, PerKey: perUser})
	if err != nil {
		t.Fatal(err)
	}
	return &recordingBroker{Broker: b}
}

func (b *recordingBroker) Subscribe(key, group string) (*pubsub.Subscription, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.keys = append(b.keys, key)
	b.groups = append(b.groups, group)
	if b.err != nil {
		return nil, b.err
	}
	return b.Broker.Subscribe(key, group)
}

func (b *recordingBroker) tries() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.keys)
}

// identity stands in for identity: it answers IsSessionActive with answer.
type identity struct {
	answer func(q contract.IsSessionActive) (contract.IsSessionActiveAnswer, error)
}

func (i identity) Answers() []dispatch.Answer {
	return []dispatch.Answer{dispatch.Answering(
		func(_ context.Context, q contract.IsSessionActive) (contract.IsSessionActiveAnswer, error) {
			return i.answer(q)
		},
	)}
}

// events stands in for the events service: it asks IsSessionActive.
type events struct{}

func (events) Asks() []dispatch.Question {
	return []dispatch.Question{dispatch.QuestionOf[contract.IsSessionActive, contract.IsSessionActiveAnswer]()}
}

// asker returns a checked dispatcher on which identity answers with
// answer.
func asker(t *testing.T, answer func(q contract.IsSessionActive) (contract.IsSessionActiveAnswer, error)) dispatch.Asker {
	t.Helper()
	d := dispatch.New(slog.New(slog.DiscardHandler))
	d.RegisterAnswers(identity{answer: answer})
	d.RegisterQuestions(events{})
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	return d
}

// active returns an asker whose identity answers that every session is
// active.
func active(t *testing.T) dispatch.Asker {
	t.Helper()
	return asker(t, func(contract.IsSessionActive) (contract.IsSessionActiveAnswer, error) {
		return contract.IsSessionActiveAnswer{Active: true}, nil
	})
}

// notAsked returns an asker whose identity fails the test when asked.
func notAsked(t *testing.T) dispatch.Asker {
	t.Helper()
	return asker(t, func(contract.IsSessionActive) (contract.IsSessionActiveAnswer, error) {
		t.Error("asked whether the session is active")
		return contract.IsSessionActiveAnswer{}, nil
	})
}

// server serves h on a real connection, each request with the session's
// user unless anonymous is set, and returns it with the channel each
// request's Handle error arrives on.
func server(t *testing.T, h *Handler, anonymous bool) (*httptest.Server, <-chan error) {
	t.Helper()
	errs := make(chan error, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !anonymous {
			r = r.WithContext(authn.WithSession(r.Context(), authn.Session{ID: sessionID, UserID: userID}))
		}
		errs <- h.Handle(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, errs
}

// get sends a GET to srv and returns its response, once its headers
// arrive, and a function that makes the client leave. The caller closes
// the response's body.
func get(t *testing.T, srv *httptest.Server) (*http.Response, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), wait)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res, cancel
}

// returned waits for a Handle to return, and returns its error.
func returned(t *testing.T, errs <-chan error) error {
	t.Helper()
	select {
	case err := <-errs:
		return err
	case <-time.After(wait):
		t.Fatal("Handle didn't return")
		return nil
	}
}

// An anonymous request gets 401 unauthenticated, and subscribes to
// nothing.
func TestHandler_Handle_Anonymous(t *testing.T) {
	t.Parallel()
	b := newBroker(t, 4, 4)
	srv, errs := server(t, NewHandler(b, notAsked(t), testOptions, nil), true)
	res, _ := get(t, srv)
	defer func() { _ = res.Body.Close() }()
	if err := returned(t, errs); !errors.Is(err, httpkit.ErrUnauthenticated) {
		t.Fatalf("got %v, want ErrUnauthenticated", err)
	}
	if b.tries() != 0 {
		t.Error("an anonymous request subscribed")
	}
}

// A stream over the server's limit gets 503 server_busy, and one over the
// user's 429 too_many_streams, holding no place; one within both opens.
// The server's limit is checked first. A stream's place frees when it ends,
// and another failure to subscribe is returned as it is.
func TestHandler_Handle_Limits(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name           string
		total, perUser int
		want           error
	}{
		{"the user's", 4, 1, httpkit.ErrTooManyStreams},
		{"the server's", 1, 4, httpkit.ErrServerBusy},
		{"both, the server's first", 1, 1, httpkit.ErrServerBusy},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := newBroker(t, tt.total, tt.perUser)
			srv, errs := server(t, NewHandler(b, active(t), testOptions, nil), false)
			first, leave := get(t, srv)
			defer func() { _ = first.Body.Close() }()

			refused, _ := get(t, srv)
			defer func() { _ = refused.Body.Close() }()
			if err := returned(t, errs); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}

			leave()
			if err := returned(t, errs); err != nil {
				t.Fatalf("the first stream's end: got %v, want nil", err)
			}
			next, _ := get(t, srv)
			defer func() { _ = next.Body.Close() }()
			if next.Header.Get("Content-Type") != "text/event-stream" {
				t.Error("no stream opened in the place the first one freed")
			}
		})
	}

	t.Run("another failure", func(t *testing.T) {
		t.Parallel()
		b := newBroker(t, 4, 4)
		b.err = errBroken
		srv, errs := server(t, NewHandler(b, notAsked(t), testOptions, nil), false)
		res, _ := get(t, srv)
		defer func() { _ = res.Body.Close() }()
		if err := returned(t, errs); !errors.Is(err, errBroken) {
			t.Fatalf("got %v, want errBroken", err)
		}
	})
}

// errBroken is a failure to subscribe that's none of the broker's own.
var errBroken = errors.New("broken")

// A stream opened once the broker is closed, as the server shuts down, is
// answered as an empty one: 200, the reconnection delay, then the end, so
// an EventSource reconnects, to the next instance, rather than give up on
// an error. Handle returns nil.
func TestHandler_Handle_BrokerClosed(t *testing.T) {
	t.Parallel()
	b := newBroker(t, 4, 4)
	b.Close()
	srv, errs := server(t, NewHandler(b, notAsked(t), testOptions, nil), false)
	res, _ := get(t, srv)
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("got %d %s, want 200 text/event-stream", res.StatusCode, res.Header.Get("Content-Type"))
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read the body to its end: %v", err)
	}
	if got, want := string(body), "retry: 3000\n\n"; got != want {
		t.Errorf("body: got %q, want %q", got, want)
	}
	if err := returned(t, errs); err != nil {
		t.Fatalf("got %v, want nil", err)
	}
}

// A stream subscribes for its session's user in the session's group, so
// the session's deletion ends it, and Handle returns nil.
func TestHandler_Handle_SessionGroup(t *testing.T) {
	t.Parallel()
	b := newBroker(t, 4, 4)
	srv, errs := server(t, NewHandler(b, active(t), testOptions, nil), false)
	res, _ := get(t, srv)
	defer func() { _ = res.Body.Close() }()

	b.mu.Lock()
	keys, groups := b.keys, b.groups
	b.mu.Unlock()
	if len(keys) != 1 || keys[0] != userID || groups[0] != sessionID {
		t.Fatalf("subscriptions: got %q in %q, want %s in %s", keys, groups, userID, sessionID)
	}

	b.CloseGroup(userID, sessionID)
	if err := returned(t, errs); err != nil {
		t.Fatalf("got %v, want nil", err)
	}
}

// assertClosed fails the test unless the stream's subscription is closed:
// the user, allowed one, can subscribe again.
func assertClosed(t *testing.T, b *recordingBroker) {
	t.Helper()
	sub, err := b.Broker.Subscribe(userID, sessionID)
	if err != nil {
		t.Fatalf("subscribe again: %v, want the stream's place free", err)
	}
	sub.Close()
}

// Once it has subscribed, a stream asks whether its session is active, for
// its session's user, and serves the stream when it is.
func TestHandler_Handle_ActiveSession(t *testing.T) {
	t.Parallel()
	b := newBroker(t, 4, 1)
	asked := make(chan contract.IsSessionActive, 1)
	h := NewHandler(b, asker(t, func(q contract.IsSessionActive) (contract.IsSessionActiveAnswer, error) {
		if b.tries() != 1 {
			t.Error("asked before subscribing")
		}
		asked <- q
		return contract.IsSessionActiveAnswer{Active: true}, nil
	}), testOptions, nil)
	srv, errs := server(t, h, false)
	res, leave := get(t, srv)
	defer func() { _ = res.Body.Close() }()

	if got := res.Header.Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type: got %q, want text/event-stream", got)
	}
	if got, want := <-asked, (contract.IsSessionActive{UserID: userID, SessionID: sessionID}); got != want {
		t.Errorf("asked: got %+v, want %+v", got, want)
	}
	leave()
	if err := returned(t, errs); err != nil {
		t.Fatalf("got %v, want nil", err)
	}
}

// A session that isn't active once the stream has subscribed ends the
// stream with 401 unauthenticated, and closes its subscription.
func TestHandler_Handle_InactiveSession(t *testing.T) {
	t.Parallel()
	b := newBroker(t, 4, 1)
	h := NewHandler(b, asker(t, func(contract.IsSessionActive) (contract.IsSessionActiveAnswer, error) {
		if b.tries() != 1 {
			t.Error("asked before subscribing")
		}
		return contract.IsSessionActiveAnswer{Active: false}, nil
	}), testOptions, nil)
	srv, errs := server(t, h, false)
	res, _ := get(t, srv)
	defer func() { _ = res.Body.Close() }()

	if err := returned(t, errs); !errors.Is(err, httpkit.ErrUnauthenticated) {
		t.Fatalf("got %v, want ErrUnauthenticated", err)
	}
	assertClosed(t, b)
}

// A failure to ask whether the session is active is returned, and closes
// the subscription.
func TestHandler_Handle_AskFails(t *testing.T) {
	t.Parallel()
	b := newBroker(t, 4, 1)
	h := NewHandler(b, asker(t, func(contract.IsSessionActive) (contract.IsSessionActiveAnswer, error) {
		return contract.IsSessionActiveAnswer{Active: true}, errBroken
	}), testOptions, nil)
	srv, errs := server(t, h, false)
	res, _ := get(t, srv)
	defer func() { _ = res.Body.Close() }()

	if err := returned(t, errs); !errors.Is(err, errBroken) {
		t.Fatalf("got %v, want errBroken", err)
	}
	assertClosed(t, b)
}

// beforeAsk runs once the stream has subscribed, and before it asks.
func TestHandler_Handle_BeforeAsk(t *testing.T) {
	t.Parallel()
	b := newBroker(t, 4, 4)
	var steps []string
	var mu sync.Mutex
	step := func(s string) {
		mu.Lock()
		defer mu.Unlock()
		steps = append(steps, s)
	}
	h := NewHandler(b, asker(t, func(contract.IsSessionActive) (contract.IsSessionActiveAnswer, error) {
		step("ask")
		return contract.IsSessionActiveAnswer{Active: false}, nil
	}), testOptions, func() {
		if b.tries() == 1 {
			step("subscribed")
		}
		step("before ask")
	})
	srv, errs := server(t, h, false)
	res, _ := get(t, srv)
	defer func() { _ = res.Body.Close() }()

	if err := returned(t, errs); !errors.Is(err, httpkit.ErrUnauthenticated) {
		t.Fatalf("got %v, want ErrUnauthenticated", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if got, want := fmt.Sprint(steps), "[subscribed before ask ask]"; got != want {
		t.Errorf("steps: got %s, want %s", got, want)
	}
}
