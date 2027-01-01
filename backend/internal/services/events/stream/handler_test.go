//go:build unit

package stream

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	"github.com/apotourlyan/ludustudii/internal/kit/sse"
	identity "github.com/apotourlyan/ludustudii/internal/services/identity/contract"
	lcards "github.com/apotourlyan/ludustudii/internal/services/lcards/contract"
)

const (
	userID    = "019a0000-0000-7000-8000-000000000001"
	sessionID = "019a0000-0000-7000-8000-000000000002"
	// wait bounds every wait for the handler, so a test that would hang
	// fails instead.
	wait = 5 * time.Second
)

var testConfig = sse.Config{Retry: 3 * time.Second, Heartbeat: time.Hour, WriteTimeout: time.Minute}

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
	b, err := pubsub.NewBroker(pubsub.Config{Buffer: 4, Total: total, PerKey: perUser})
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

// newHandler returns a Handler on b, with testConfig, that asks
// whether a stream's session is active with isSessionActive. Its streams'
// sessions expire later than any of these tests runs, so it never ends one.
func newHandler(b broker, isSessionActive func(context.Context, identity.IsSessionActive) (identity.IsSessionActiveAnswer, error)) *Handler {
	return NewHandler(slog.New(slog.DiscardHandler), b, isSessionActive, noChange, func(string, string) {}, testConfig)
}

// active answers that every session is active, expiring in an hour.
func active(context.Context, identity.IsSessionActive) (identity.IsSessionActiveAnswer, error) {
	return identity.IsSessionActiveAnswer{IsActive: true, ExpiresAt: time.Now().Add(time.Hour)}, nil
}

// noChange answers that no user's cards ever changed.
func noChange(context.Context, lcards.LatestChange) (lcards.LatestChangeAnswer, error) {
	return lcards.LatestChangeAnswer{}, nil
}

// notAsked returns a question that fails the test when it's asked.
func notAsked(t *testing.T) func(context.Context, identity.IsSessionActive) (identity.IsSessionActiveAnswer, error) {
	t.Helper()
	return func(context.Context, identity.IsSessionActive) (identity.IsSessionActiveAnswer, error) {
		t.Error("asked whether the session is active")
		return identity.IsSessionActiveAnswer{}, nil
	}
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
	srv, errs := server(t, newHandler(b, notAsked(t)), true)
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
			srv, errs := server(t, newHandler(b, active), false)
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
		srv, errs := server(t, newHandler(b, notAsked(t)), false)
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
// answered as an empty one: 200, the reconnection delay, the heartbeat,
// then the end, so an EventSource reconnects, to the next instance, rather
// than give up on an error. Handle returns nil.
func TestHandler_Handle_BrokerClosed(t *testing.T) {
	t.Parallel()
	b := newBroker(t, 4, 4)
	b.Close()
	srv, errs := server(t, newHandler(b, notAsked(t)), false)
	res, _ := get(t, srv)
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("got %d %s, want 200 text/event-stream", res.StatusCode, res.Header.Get("Content-Type"))
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read the body to its end: %v", err)
	}
	const heartbeat = "event: heartbeat\ndata: {\"interval_ms\":3600000}\n\n"
	if got, want := string(body), "retry: 3000\n\n"+heartbeat; got != want {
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
	srv, errs := server(t, newHandler(b, active), false)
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
	asked := make(chan identity.IsSessionActive, 1)
	h := newHandler(b, func(_ context.Context, q identity.IsSessionActive) (identity.IsSessionActiveAnswer, error) {
		if b.tries() != 1 {
			t.Error("asked before subscribing")
		}
		asked <- q
		return identity.IsSessionActiveAnswer{IsActive: true, ExpiresAt: time.Now().Add(time.Hour)}, nil
	})
	srv, errs := server(t, h, false)
	res, leave := get(t, srv)
	defer func() { _ = res.Body.Close() }()

	if got := res.Header.Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type: got %q, want text/event-stream", got)
	}
	if got, want := <-asked, (identity.IsSessionActive{UserID: userID, SessionID: sessionID}); got != want {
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
	h := newHandler(b, func(context.Context, identity.IsSessionActive) (identity.IsSessionActiveAnswer, error) {
		if b.tries() != 1 {
			t.Error("asked before subscribing")
		}
		return identity.IsSessionActiveAnswer{IsActive: false}, nil
	})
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
	h := newHandler(b, func(context.Context, identity.IsSessionActive) (identity.IsSessionActiveAnswer, error) {
		return identity.IsSessionActiveAnswer{IsActive: true}, errBroken
	})
	srv, errs := server(t, h, false)
	res, _ := get(t, srv)
	defer func() { _ = res.Body.Close() }()

	if err := returned(t, errs); !errors.Is(err, errBroken) {
		t.Fatalf("got %v, want errBroken", err)
	}
	assertClosed(t, b)
}

// eventsOf returns the events of a stream's body, without their own IDs, in the
// order of their text, after checking that it starts with the heartbeat.
func eventsOf(t *testing.T, body string) []string {
	t.Helper()
	const start = "retry: 3000\n\nevent: heartbeat\ndata: {\"interval_ms\":3600000}\n\n"
	rest, ok := strings.CutPrefix(body, start)
	if !ok {
		t.Fatalf("body: got %q, want it to start with %q", body, start)
	}
	var events []string
	for event := range strings.SplitSeq(strings.TrimSuffix(rest, "\n\n"), "\n\n") {
		_, event, _ = strings.Cut(event, "\n")
		events = append(events, event)
	}
	slices.Sort(events)
	return events
}

// Once its session is known to be active, a stream asks for the latest change
// to its user's cards, and gets its number once it opens. It also gets a change
// saved right after the number was read, since it has already subscribed.
// Which comes first doesn't matter.
func TestHandler_Handle_LatestChange(t *testing.T) {
	t.Parallel()
	b := newBroker(t, 4, 1)
	sessionChecked := false
	h := newHandler(b, func(ctx context.Context, q identity.IsSessionActive) (identity.IsSessionActiveAnswer, error) {
		sessionChecked = true
		return active(ctx, q)
	})
	h.latestChange = func(_ context.Context, q lcards.LatestChange) (lcards.LatestChangeAnswer, error) {
		if !sessionChecked {
			t.Error("asked for the latest change before the session was checked")
		}
		if q.OwnerID != userID {
			t.Errorf("asked for the changes of %q, want %q", q.OwnerID, userID)
		}
		b.Publish(userID, []byte("id: 1\nevent: card.created\ndata: {\"change_number\":8}\n\n"))
		return lcards.LatestChangeAnswer{ChangeNumber: 7}, nil
	}
	srv, errs := server(t, h, false)
	res, _ := get(t, srv)
	defer func() { _ = res.Body.Close() }()

	// The stream is open, and ends after the events it holds.
	b.CloseGroup(userID, sessionID)
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read the body to its end: %v", err)
	}
	want := []string{
		"event: card.created\ndata: {\"change_number\":8}",
		"event: card.latest_change\ndata: {\"change_number\":7}",
	}
	if got := eventsOf(t, string(body)); !slices.Equal(got, want) {
		t.Errorf("events: got %q, want %q", got, want)
	}
	if err := returned(t, errs); err != nil {
		t.Fatalf("got %v, want nil", err)
	}
}

// The latest change's number goes to the user's other streams too, and to no
// other user's.
func TestHandler_Handle_LatestChangeToTheUsersStreams(t *testing.T) {
	t.Parallel()
	b := newBroker(t, 4, 2)
	sameUsers, err := b.Broker.Subscribe(userID, "another session")
	if err != nil {
		t.Fatal(err)
	}
	others, err := b.Broker.Subscribe("another user", "their session")
	if err != nil {
		t.Fatal(err)
	}
	h := newHandler(b, active)
	srv, errs := server(t, h, false)
	res, leave := get(t, srv)
	defer func() { _ = res.Body.Close() }()

	// The stream is open, so the number has been published.
	select {
	case e := <-sameUsers.Events():
		if want := "event: card.latest_change\ndata: {\"change_number\":0}\n\n"; !strings.HasSuffix(string(e), want) {
			t.Errorf("the user's other stream: got %q, want %q", e, want)
		}
	default:
		t.Error("the user's other stream didn't get the number")
	}
	select {
	case e := <-others.Events():
		t.Errorf("another user's stream got %q", e)
	default:
	}
	leave()
	if err := returned(t, errs); err != nil {
		t.Fatalf("got %v, want nil", err)
	}
}

// When asking for the latest change fails, the stream doesn't open: the
// error is returned, and the subscription closed.
func TestHandler_Handle_LatestChangeFails(t *testing.T) {
	t.Parallel()
	b := newBroker(t, 4, 1)
	h := newHandler(b, active)
	h.latestChange = func(context.Context, lcards.LatestChange) (lcards.LatestChangeAnswer, error) {
		return lcards.LatestChangeAnswer{ChangeNumber: 7}, errBroken
	}
	srv, errs := server(t, h, false)
	res, _ := get(t, srv)
	defer func() { _ = res.Body.Close() }()

	if err := returned(t, errs); !errors.Is(err, errBroken) {
		t.Fatalf("got %v, want errBroken", err)
	}
	if got := res.Header.Get("Content-Type"); got == "text/event-stream" {
		t.Error("the stream opened")
	}
	assertClosed(t, b)
}

// A stream whose client leaves while it asks whether its session is
// active stops asking, returns an error wrapping context.Canceled, which
// the error handler takes for the client leaving, and closes its
// subscription.
func TestHandler_Handle_LeavesWhileAsking(t *testing.T) {
	t.Parallel()
	b := newBroker(t, 4, 1)
	asking := make(chan struct{})
	h := newHandler(b, func(ctx context.Context, _ identity.IsSessionActive) (identity.IsSessionActiveAnswer, error) {
		close(asking)
		<-ctx.Done()
		return identity.IsSessionActiveAnswer{}, ctx.Err()
	})
	ctx, leave := context.WithCancel(authn.WithSession(t.Context(), authn.Session{ID: sessionID, UserID: userID}))
	defer leave()
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	errs := make(chan error, 1)
	go func() { errs <- h.Handle(newStreamWriter(), r) }()

	select {
	case <-asking:
	case <-time.After(wait):
		t.Fatal("didn't ask whether the session is active")
	}
	leave()
	if err := returned(t, errs); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	assertClosed(t, b)
}
