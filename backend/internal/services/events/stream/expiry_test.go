//go:build unit

package stream

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	"github.com/apotourlyan/ludustudii/internal/kit/sse"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

// These tests run in a synctest bubble, whose clock moves only when every
// goroutine in it waits, so a session's expiry comes at once, and exactly
// when it's due. The stream's heartbeat is longer than any test runs.
var bubbleConfig = sse.Config{Retry: 3 * time.Second, Heartbeat: 1000 * time.Hour, WriteTimeout: time.Minute}

// sessionEnds stands in for the endSession a Handler gets: it records each
// session it's asked to end, as "userID/sessionID", and closes the
// session's subscriptions on its broker, as the real one does after
// session.ended, so the session's streams end.
type sessionEnds struct {
	broker *recordingBroker

	mu       sync.Mutex
	sessions []string
}

func (e *sessionEnds) endSession(userID, sessionID string) {
	e.mu.Lock()
	e.sessions = append(e.sessions, userID+"/"+sessionID)
	e.mu.Unlock()
	e.broker.CloseGroup(userID, sessionID)
}

// ended returns the sessions it was asked to end.
func (e *sessionEnds) ended() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.sessions)
}

// streamWriter is a ResponseWriter that records what a stream writes, and
// takes its write deadlines and flushes, as a connection does; an
// httptest.ResponseRecorder can't set a deadline.
type streamWriter struct {
	header http.Header

	mu   sync.Mutex
	body strings.Builder
}

func newStreamWriter() *streamWriter { return &streamWriter{header: http.Header{}} }

func (w *streamWriter) Header() http.Header { return w.header }
func (w *streamWriter) WriteHeader(int)     {}

func (w *streamWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.body.Write(p)
}

func (w *streamWriter) Flush()                           {}
func (w *streamWriter) SetWriteDeadline(time.Time) error { return nil }

func (w *streamWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.body.String()
}

// stubAsker answers each IsSessionActive with the next of its answers, and
// records when it was asked, by the bubble's clock. Past its answers, it
// fails the test.
type stubAsker struct {
	t       *testing.T
	answers []answer

	mu    sync.Mutex
	asked []time.Time
}

// answer is one of a stubAsker's answers: the session's expiry, this long
// from when it's asked, and active when it's positive, or a failure. before,
// unless nil, runs as it's asked, before it answers.
type answer struct {
	expiresIn time.Duration
	err       error
	before    func()
}

func (a *stubAsker) ask(_ context.Context, q contract.IsSessionActive) (contract.IsSessionActiveAnswer, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if q != (contract.IsSessionActive{UserID: userID, SessionID: sessionID}) {
		a.t.Errorf("asked about %+v, want the stream's session", q)
	}
	now := time.Now()
	a.asked = append(a.asked, now)
	if len(a.asked) > len(a.answers) {
		a.t.Errorf("asked %d times, want %d", len(a.asked), len(a.answers))
		return contract.IsSessionActiveAnswer{}, errors.New("no more answers")
	}
	next := a.answers[len(a.asked)-1]
	if next.before != nil {
		next.before()
	}
	if next.err != nil {
		return contract.IsSessionActiveAnswer{}, next.err
	}
	return contract.IsSessionActiveAnswer{IsActive: next.expiresIn > 0, ExpiresAt: now.Add(next.expiresIn)}, nil
}

// askedAfter returns how long after start each question was asked.
func (a *stubAsker) askedAfter(start time.Time) []time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	var after []time.Duration
	for _, at := range a.asked {
		after = append(after, at.Sub(start))
	}
	return after
}

// bubbleStream is a stream that a test in a bubble opened: what it wrote,
// its Handle's result once it returns, and the request's end.
type bubbleStream struct {
	w     *streamWriter
	err   chan error
	leave context.CancelFunc
}

// openInBubble serves a GET of the stream with h, for the test's session,
// in a goroutine of the bubble, and returns once the stream waits.
func openInBubble(t *testing.T, h *Handler) *bubbleStream {
	t.Helper()
	ctx, leave := context.WithCancel(authn.WithSession(t.Context(), authn.Session{ID: sessionID, UserID: userID}))
	t.Cleanup(leave)
	s := &bubbleStream{w: newStreamWriter(), err: make(chan error, 1), leave: leave}
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	go func() { s.err <- h.Handle(s.w, r) }()
	synctest.Wait()
	return s
}

// ended reports whether the stream's Handle has returned, and fails the
// test unless it returned nil.
func (s *bubbleStream) ended(t *testing.T) bool {
	t.Helper()
	select {
	case err := <-s.err:
		if err != nil {
			t.Errorf("Handle: got %v, want nil", err)
		}
		return true
	default:
		return false
	}
}

// bubbleHandler returns a Handler in the bubble on a new broker that allows
// perUser streams per user, asking a, logging to the returned buffer, and
// ending sessions through the returned sessionEnds.
func bubbleHandler(t *testing.T, a *stubAsker, perUser int) (*Handler, *recordingBroker, *bytes.Buffer, *sessionEnds) {
	t.Helper()
	b := newBroker(t, 4, perUser)
	var logs bytes.Buffer
	ends := &sessionEnds{broker: b}
	h := NewHandler(slog.New(slog.NewTextHandler(&logs, nil)), b, a.ask, noChange, ends.endSession, bubbleConfig)
	return h, b, &logs, ends
}

// theSession is the test's session, as sessionEnds records it.
const theSession = userID + "/" + sessionID

// subscribeSession subscribes to b in the test's session, as another of
// its streams. A test calls it once its own stream is open, so the number that
// one publishes as it opens doesn't reach this one.
func subscribeSession(t *testing.T, b *recordingBroker) *pubsub.Subscription {
	t.Helper()
	sub, err := b.Broker.Subscribe(userID, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sub.Close)
	return sub
}

// drain returns the events sub holds, and whether it's still open.
func drain(sub *pubsub.Subscription) (events []string, open bool) {
	for {
		select {
		case e, ok := <-sub.Events():
			if !ok {
				return events, false
			}
			events = append(events, string(e))
		default:
			return events, true
		}
	}
}

// A session that has expired when the timer for its expiry fires has its
// streams ended, this one and the session's others, with endSession, given
// the session's IDs, once, and Handle returns nil.
func TestHandler_Handle_ExpiredSession(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := &stubAsker{t: t, answers: []answer{{expiresIn: time.Hour}, {expiresIn: -time.Second}}}
		h, b, _, ends := bubbleHandler(t, a, 2)
		start := time.Now()
		s := openInBubble(t, h)
		other := subscribeSession(t, b)

		time.Sleep(time.Hour - time.Nanosecond)
		synctest.Wait()
		if s.ended(t) {
			t.Fatal("the stream ended before its session's expiry")
		}
		time.Sleep(time.Nanosecond)
		synctest.Wait()

		if !s.ended(t) {
			t.Fatal("the stream is open after its session expired")
		}
		if got, want := ends.ended(), []string{theSession}; !slices.Equal(got, want) {
			t.Errorf("ended sessions: got %q, want %q", got, want)
		}
		if events, open := drain(other); open || len(events) != 0 {
			t.Errorf("the session's other stream: got %q, open %v, want it ended", events, open)
		}
		if got, want := a.askedAfter(start), []time.Duration{0, time.Hour}; !slices.Equal(got, want) {
			t.Errorf("asked after: got %v, want %v", got, want)
		}
	})
}

// A session used meanwhile has a later expiry when the timer fires: the
// timer is set again for it, and the stream stays open until then.
func TestHandler_Handle_SessionUsedMeanwhile(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := &stubAsker{t: t, answers: []answer{{expiresIn: time.Hour}, {expiresIn: 2 * time.Hour}, {expiresIn: -time.Second}}}
		h, b, _, ends := bubbleHandler(t, a, 2)
		start := time.Now()
		s := openInBubble(t, h)
		other := subscribeSession(t, b)

		time.Sleep(2 * time.Hour)
		synctest.Wait()
		if s.ended(t) {
			t.Fatal("the stream of a session used meanwhile ended")
		}
		if events, open := drain(other); !open || len(events) != 0 {
			t.Errorf("the session's other stream: got %q, open %v, want it open without events", events, open)
		}
		if got := ends.ended(); len(got) != 0 {
			t.Errorf("a session used meanwhile ended: got %q", got)
		}

		time.Sleep(time.Hour)
		synctest.Wait()
		if !s.ended(t) {
			t.Fatal("the stream is open after the session's later expiry")
		}
		if got, want := ends.ended(), []string{theSession}; !slices.Equal(got, want) {
			t.Errorf("ended sessions: got %q, want %q", got, want)
		}
		if got, want := a.askedAfter(start), []time.Duration{0, time.Hour, 3 * time.Hour}; !slices.Equal(got, want) {
			t.Errorf("asked after: got %v, want %v", got, want)
		}
	})
}

// A failure to answer at the session's expiry is logged, and ends this
// stream alone, by closing its subscription, without ending the session
// (endSession) or sending session.ended: the session may still be active.
// The stream first writes what its subscription holds, here events
// published as the answer failed: the stream's relay takes the first at
// once, and the others wait in the subscription's buffer. The session's
// other streams stay open. Its EventSource reconnects, and asks again as it
// opens.
func TestHandler_Handle_ExpiryAskFails(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		changes := []string{"event: test\ndata: 1\n\n", "event: test\ndata: 2\n\n", "event: test\ndata: 3\n\n"}
		a := &stubAsker{t: t, answers: []answer{{expiresIn: time.Hour}, {err: errBroken}}}
		// With the other stream, the user is at its limit until this one's
		// subscription closes (assertClosed).
		h, b, logs, ends := bubbleHandler(t, a, 2)
		a.answers[1].before = func() {
			for _, c := range changes {
				b.Publish(userID, []byte(c))
			}
		}
		s := openInBubble(t, h)
		other := subscribeSession(t, b)

		time.Sleep(time.Hour)
		synctest.Wait()

		if !s.ended(t) {
			t.Fatal("the stream is open after a failed answer")
		}
		body := s.w.String()
		if !strings.HasSuffix(body, strings.Join(changes, "")) {
			t.Errorf("body: got %q, want it to end with the events its subscription held", body)
		}
		if got := ends.ended(); len(got) != 0 {
			t.Errorf("a failed answer ended the session: got %q", got)
		}
		if events, open := drain(other); !open || !slices.Equal(events, changes) {
			t.Errorf("the session's other stream: got %q, open %v, want the events, and it open", events, open)
		}
		if got := logs.String(); !strings.Contains(got, "level=ERROR") || !strings.Contains(got, errBroken.Error()) {
			t.Errorf("logs: got %q, want the failure at error", got)
		}
		assertClosed(t, b)
	})
}

// The request ending stops the timer: Handle returns once nothing it
// started runs, and nothing asks at the session's expiry.
func TestHandler_Handle_RequestEndStopsTheTimer(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := &stubAsker{t: t, answers: []answer{{expiresIn: time.Hour}}}
		h, b, _, ends := bubbleHandler(t, a, 1)
		start := time.Now()
		s := openInBubble(t, h)

		time.Sleep(30 * time.Minute)
		s.leave()
		synctest.Wait()
		if !s.ended(t) {
			t.Fatal("the stream is open after its request ended")
		}

		time.Sleep(2 * time.Hour)
		synctest.Wait()
		if got, want := a.askedAfter(start), []time.Duration{0}; !slices.Equal(got, want) {
			t.Errorf("asked after: got %v, want %v: the timer outlived the request", got, want)
		}
		if got := ends.ended(); len(got) != 0 {
			t.Errorf("ended sessions: got %q, want none", got)
		}
		assertClosed(t, b)
	})
}
