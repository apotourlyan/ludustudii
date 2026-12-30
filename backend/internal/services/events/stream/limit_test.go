//go:build unit

package stream

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/apotourlyan/ludustudii/internal/app/pipeline"
	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

// These tests run the stream behind the request's time limit (ADR 0079), in
// a synctest bubble, whose clock moves only when every goroutine in it waits.

// requestLimit is the limit these tests give the stream's request.
const requestLimit = time.Minute

// limited returns h behind requestLimit, after a login check that takes
// loginCheck of it.
func limited(h *Handler, loginCheck time.Duration) httpkit.HandlerFunc {
	return httpkit.Timeout(requestLimit)(func(w http.ResponseWriter, r *http.Request) error {
		time.Sleep(loginCheck)
		return h.Handle(w, r.WithContext(
			authn.WithSession(r.Context(), authn.Session{ID: sessionID, UserID: userID})))
	})
}

// deadlineRecorder is a ResponseRecorder that takes a write deadline, as a
// connection does, and ignores it. Without it, a stream that opens by mistake
// would fail to clear the deadline, with a 500 that passes for the limit's.
type deadlineRecorder struct{ *httptest.ResponseRecorder }

func (deadlineRecorder) SetWriteDeadline(time.Time) error { return nil }

// Opening a stream has one limit in total, the login check and the question
// together: neither reaches it alone, and the client gets a 500 once it has
// passed. That holds too for a question that answers all the same, too late.
// No stream opens, and the subscription is closed.
func TestHandler_Handle_SlowOpening(t *testing.T) {
	t.Parallel()
	const step = requestLimit * 2 / 3
	for _, tt := range []struct {
		name string
		ask  func(context.Context, contract.IsSessionActive) (contract.IsSessionActiveAnswer, error)
		took time.Duration
	}{
		{"the question stops with its context", func(ctx context.Context, q contract.IsSessionActive) (contract.IsSessionActiveAnswer, error) {
			select {
			case <-ctx.Done():
				return contract.IsSessionActiveAnswer{}, ctx.Err()
			case <-time.After(step):
				return active(ctx, q)
			}
		}, requestLimit},
		{"the question answers too late", func(ctx context.Context, q contract.IsSessionActive) (contract.IsSessionActiveAnswer, error) {
			time.Sleep(step)
			return active(ctx, q)
		}, 2 * step},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				b := newBroker(t, 4, 1)
				h := httpkit.AsHandler(limited(newHandler(b, tt.ask), step),
					pipeline.ErrorHandler(slog.New(slog.DiscardHandler)))
				rec := deadlineRecorder{httptest.NewRecorder()}
				start := time.Now()

				h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

				if rec.Code != http.StatusInternalServerError {
					t.Errorf("status: got %d, want 500", rec.Code)
				}
				if elapsed := time.Since(start); elapsed != tt.took {
					t.Errorf("took %v, want %v", elapsed, tt.took)
				}
				assertClosed(t, b)
			})
		})
	}
}

// An open stream outlives its request's limit: it asks again when its
// session expires, on a context that is still live, and stays open, until
// its client leaves.
func TestHandler_Handle_OutlivesLimit(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const expiresIn = 10 * requestLimit
		a := &stubAsker{t: t, answers: []answer{{expiresIn: expiresIn}, {expiresIn: time.Hour}}}
		b := newBroker(t, 4, 1)
		h := newHandler(b, func(ctx context.Context, q contract.IsSessionActive) (contract.IsSessionActiveAnswer, error) {
			if err := ctx.Err(); err != nil {
				t.Errorf("asked on a context that ended with %v", err)
			}
			return a.ask(ctx, q)
		})
		ctx, leave := context.WithCancel(t.Context())
		defer leave()
		start := time.Now()
		errs := make(chan error, 1)
		go func() {
			errs <- limited(h, requestLimit-1)(newStreamWriter(),
				httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil))
		}()

		time.Sleep(20 * requestLimit)
		synctest.Wait()
		select {
		case err := <-errs:
			t.Fatalf("the stream ended with %v while its client was there", err)
		default:
		}
		opened := requestLimit - 1
		if got, want := a.askedAfter(start), []time.Duration{opened, opened + expiresIn}; !slices.Equal(got, want) {
			t.Errorf("asked after: got %v, want %v", got, want)
		}

		leave()
		if err := <-errs; err != nil {
			t.Errorf("got %v once the client left, want nil", err)
		}
		assertClosed(t, b)
	})
}

// A client that leaves while the stream opens passes for just that, not for
// a timeout.
func TestHandler_Handle_LeavesWithinLimit(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		b := newBroker(t, 4, 1)
		h := newHandler(b, func(ctx context.Context, _ contract.IsSessionActive) (contract.IsSessionActiveAnswer, error) {
			<-ctx.Done()
			return contract.IsSessionActiveAnswer{}, ctx.Err()
		})
		ctx, leave := context.WithCancel(t.Context())
		defer leave()
		time.AfterFunc(requestLimit/2, leave)

		err := limited(h, 0)(newStreamWriter(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil))

		if !errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got %v, want only %v", err, context.Canceled)
		}
		assertClosed(t, b)
	})
}
