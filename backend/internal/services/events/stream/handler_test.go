//go:build unit

package stream

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
)

const (
	userID    = "019a0000-0000-7000-8000-000000000001"
	sessionID = "019a0000-0000-7000-8000-000000000002"
	// wait bounds every wait for the handler, so a test that would hang
	// fails instead.
	wait = 5 * time.Second
)

// chunk is what the handler flushed at once, with the write deadline it
// had set before it.
type chunk struct {
	data     string
	deadline time.Time
}

// streamWriter is a ResponseWriter that a ResponseController can set write
// deadlines on and flush. It sends each flushed chunk on chunks, and fails
// writes once failWrites is set.
type streamWriter struct {
	header http.Header
	chunks chan chunk

	mu          sync.Mutex
	status      int
	buf         strings.Builder
	deadline    time.Time
	deadlines   []time.Time
	deadlineErr error
	failWrites  bool
}

func newStreamWriter() *streamWriter {
	return &streamWriter{header: http.Header{}, chunks: make(chan chunk, 16)}
}

func (w *streamWriter) Header() http.Header { return w.header }

func (w *streamWriter) WriteHeader(status int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.status == 0 {
		w.status = status
	}
}

func (w *streamWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.failWrites {
		return 0, errors.New("connection reset")
	}
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.buf.Write(p)
}

func (w *streamWriter) SetWriteDeadline(t time.Time) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.deadlineErr != nil {
		return w.deadlineErr
	}
	w.deadline = t
	w.deadlines = append(w.deadlines, t)
	return nil
}

func (w *streamWriter) FlushError() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	// A chunk past what chunks holds is dropped, so a test that reads
	// none, such as one of a stream's end, never blocks the handler.
	select {
	case w.chunks <- chunk{data: w.buf.String(), deadline: w.deadline}:
	default:
	}
	w.buf.Reset()
	return nil
}

func (w *streamWriter) setFailWrites() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.failWrites = true
}

func (w *streamWriter) statusCode() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.status
}

// next returns the next chunk the handler flushes.
func (w *streamWriter) next(t *testing.T) chunk {
	t.Helper()
	select {
	case c := <-w.chunks:
		return c
	case <-time.After(wait):
		t.Fatal("no chunk flushed")
		return chunk{}
	}
}

// recordingBroker is a broker that keeps the subscriptions it makes, so a
// test can check they're closed.
type recordingBroker struct {
	*pubsub.Broker
	err error

	mu     sync.Mutex
	subs   []*pubsub.Subscription
	keys   []string
	groups []string
}

// newRecordingBroker returns a recording broker with limits on streams
// that only the test of the limits reaches.
func newRecordingBroker(t *testing.T) *recordingBroker {
	t.Helper()
	return newLimitedBroker(t, 4, 4)
}

// newLimitedBroker returns a recording broker with limits of total streams
// for the whole server and perUser per user.
func newLimitedBroker(t *testing.T, total, perUser int) *recordingBroker {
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
	s, err := b.Broker.Subscribe(key, group)
	if err == nil {
		b.subs = append(b.subs, s)
	}
	return s, err
}

// assertClosed fails the test unless the broker made one subscription, for
// userID in sessionID's group, and it's closed.
func (b *recordingBroker) assertClosed(t *testing.T) {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.subs) != 1 || b.keys[0] != userID || b.groups[0] != sessionID {
		t.Fatalf("subscriptions: got %d for %q in %q, want 1 for %s in %s", len(b.subs), b.keys, b.groups, userID, sessionID)
	}
	timeout := time.After(wait)
	for {
		select {
		case _, ok := <-b.subs[0].Events():
			if !ok {
				return
			}
		case <-timeout:
			t.Fatal("the subscription is still open")
		}
	}
}

var testTiming = Timing{WriteTimeout: time.Minute, HeartbeatInterval: time.Hour, RetryDelay: 3 * time.Second}

// serve runs Handle in a goroutine on a request of method with the
// session's user, or anonymous when anonymous is set, and returns the
// channel its error arrives on, and a function that cancels the request.
func serve(t *testing.T, h *Handler, w http.ResponseWriter, method string, anonymous bool) (<-chan error, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	if !anonymous {
		ctx = authn.WithSession(ctx, authn.Session{ID: sessionID, UserID: userID})
	}
	r := httptest.NewRequestWithContext(ctx, method, "/api/events", nil)
	done := make(chan error, 1)
	go func() { done <- h.Handle(w, r) }()
	return done, cancel
}

// returned waits for Handle to return, and returns its error.
func returned(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(wait):
		t.Fatal("Handle didn't return")
		return nil
	}
}

// open starts a stream and checks its start: the headers, then the retry
// field, flushed on its own.
func open(t *testing.T, h *Handler, w *streamWriter) (<-chan error, context.CancelFunc) {
	t.Helper()
	start := time.Now()
	done, cancel := serve(t, h, w, http.MethodGet, false)
	first := w.next(t)
	if first.data != "retry: 3000\n\n" {
		t.Fatalf("first chunk: got %q, want the retry field", first.data)
	}
	if !first.deadline.After(start) {
		t.Errorf("first write's deadline: got %v, want one after %v", first.deadline, start)
	}
	if got := w.statusCode(); got != http.StatusOK {
		t.Errorf("status: got %d, want 200", got)
	}
	for name, want := range map[string]string{"Content-Type": "text/event-stream", "X-Accel-Buffering": "no"} {
		if got := w.Header().Get(name); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
	return done, cancel
}

func TestHandler_Handle_Anonymous(t *testing.T) {
	t.Parallel()
	b := newRecordingBroker(t)
	w := newStreamWriter()
	done, _ := serve(t, NewHandler(b, testTiming), w, http.MethodGet, true)
	if err := returned(t, done); !errors.Is(err, httpkit.ErrUnauthenticated) {
		t.Fatalf("got %v, want ErrUnauthenticated", err)
	}
	if len(b.subs) != 0 || w.statusCode() != 0 {
		t.Error("an anonymous request subscribed or wrote")
	}
}

// A failure to subscribe, or to clear the server's write deadline, comes
// before anything is written, so it's returned for the error handler.
func TestHandler_Handle_FailsBeforeCommitting(t *testing.T) {
	t.Parallel()

	t.Run("subscribe", func(t *testing.T) {
		t.Parallel()
		b := newRecordingBroker(t)
		b.err = pubsub.ErrClosed
		w := newStreamWriter()
		done, _ := serve(t, NewHandler(b, testTiming), w, http.MethodGet, false)
		if err := returned(t, done); !errors.Is(err, pubsub.ErrClosed) {
			t.Fatalf("got %v, want ErrClosed", err)
		}
		if w.statusCode() != 0 {
			t.Error("the response was committed")
		}
	})

	t.Run("clear the write deadline", func(t *testing.T) {
		t.Parallel()
		b := newRecordingBroker(t)
		w := newStreamWriter()
		w.deadlineErr = http.ErrNotSupported
		done, _ := serve(t, NewHandler(b, testTiming), w, http.MethodGet, false)
		if err := returned(t, done); !errors.Is(err, http.ErrNotSupported) {
			t.Fatalf("got %v, want ErrNotSupported", err)
		}
		if w.statusCode() != 0 {
			t.Error("the response was committed")
		}
		b.assertClosed(t)
	})
}

// A stream over the server's limit gets 503 server_busy, and one over the
// user's 429 too_many_streams, before anything is written, holding no
// place; one within both opens. The server's limit is checked first.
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
			b := newLimitedBroker(t, tt.total, tt.perUser)
			h := NewHandler(b, testTiming)
			_, cancel := open(t, h, newStreamWriter())
			defer cancel()

			w := newStreamWriter()
			done, _ := serve(t, h, w, http.MethodGet, false)
			if err := returned(t, done); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if w.statusCode() != 0 {
				t.Error("the response was committed")
			}
			b.mu.Lock()
			defer b.mu.Unlock()
			if len(b.keys) != 2 || len(b.subs) != 1 {
				t.Errorf("subscriptions: got %d of %d tries, want 1 of 2", len(b.subs), len(b.keys))
			}
		})
	}
}

// The server's write deadline is cleared before anything is written, and
// each write then gets its own.
func TestHandler_Handle_ClearsTheServersDeadline(t *testing.T) {
	t.Parallel()
	b := newRecordingBroker(t)
	w := newStreamWriter()
	w.deadline = time.Now() // The server's, which the stream mustn't keep.
	done, cancel := open(t, NewHandler(b, testTiming), w)
	cancel()
	if err := returned(t, done); err != nil {
		t.Fatal(err)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	// One to clear, one for the retry field.
	if len(w.deadlines) != 2 || !w.deadlines[0].IsZero() || w.deadlines[1].IsZero() {
		t.Errorf("deadlines set: got %v, want a cleared one, then one for the write", w.deadlines)
	}
}

// A HEAD gets the stream's headers and ends after the first flush.
func TestHandler_Handle_Head(t *testing.T) {
	t.Parallel()
	b := newRecordingBroker(t)
	w := newStreamWriter()
	done, _ := serve(t, NewHandler(b, testTiming), w, http.MethodHead, false)
	if err := returned(t, done); err != nil {
		t.Fatal(err)
	}
	if got := w.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type: got %q, want text/event-stream", got)
	}
	w.next(t) // The retry field, which net/http doesn't send for a HEAD.
	b.assertClosed(t)
}

// Each event is written as it was published, flushed on its own with a
// deadline of its own.
func TestHandler_Handle_WritesEvents(t *testing.T) {
	t.Parallel()
	b := newRecordingBroker(t)
	w := newStreamWriter()
	done, cancel := open(t, NewHandler(b, testTiming), w)

	for _, event := range []string{"id: 1\nevent: card.created\ndata: {}\n\n", "id: 2\nevent: card.created\ndata: {}\n\n"} {
		before := time.Now()
		b.Publish(userID, []byte(event))
		c := w.next(t)
		if c.data != event {
			t.Errorf("chunk: got %q, want %q", c.data, event)
		}
		if !c.deadline.After(before.Add(testTiming.WriteTimeout - time.Second)) {
			t.Errorf("deadline: got %v, want the write timeout from %v", c.deadline, before)
		}
	}
	b.Publish("019a0000-0000-7000-8000-000000000003", []byte("another user's"))

	cancel()
	if err := returned(t, done); err != nil {
		t.Fatal(err)
	}
	select {
	case c := <-w.chunks:
		t.Errorf("unexpected chunk %q", c.data)
	default:
	}
}

// A stream silent for the heartbeat interval writes a comment, and keeps
// doing so.
func TestHandler_Handle_Heartbeat(t *testing.T) {
	t.Parallel()
	b := newRecordingBroker(t)
	w := newStreamWriter()
	timing := testTiming
	timing.HeartbeatInterval = 10 * time.Millisecond
	done, cancel := open(t, NewHandler(b, timing), w)

	for range 2 {
		if c := w.next(t); c.data != ": heartbeat\n\n" {
			t.Fatalf("chunk: got %q, want a heartbeat comment", c.data)
		}
	}
	cancel()
	if err := returned(t, done); err != nil {
		t.Fatal(err)
	}
}

// However a committed stream ends, Handle returns nil and closes its
// subscription. A subscription closes when its buffer is full, as the
// broker's tests show, when its group closes, or when the broker closes,
// which stands in for the full buffer.
func TestHandler_Handle_Endings(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(b *recordingBroker, w *streamWriter, cancel context.CancelFunc){
		"the client left": func(_ *recordingBroker, _ *streamWriter, cancel context.CancelFunc) {
			cancel()
		},
		// As when the stream fell behind, or the server shuts down.
		"the subscription closed": func(b *recordingBroker, _ *streamWriter, _ context.CancelFunc) {
			b.Close()
		},
		"the session was deleted": func(b *recordingBroker, _ *streamWriter, _ context.CancelFunc) {
			b.CloseGroup(userID, sessionID)
		},
		"a write failed": func(_ *recordingBroker, w *streamWriter, _ context.CancelFunc) {
			w.setFailWrites() // The next heartbeat fails.
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newRecordingBroker(t)
			w := newStreamWriter()
			timing := testTiming
			timing.HeartbeatInterval = 10 * time.Millisecond
			done, cancel := open(t, NewHandler(b, timing), w)
			end(b, w, cancel)
			if err := returned(t, done); err != nil {
				t.Fatalf("got %v, want nil", err)
			}
			b.assertClosed(t)
		})
	}
}
