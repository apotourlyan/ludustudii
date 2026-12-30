//go:build unit

package httpkit

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// The context of the steps after Timeout ends once the limit has passed. A
// handler that waits past it fails with a deadline exceeded, and not with
// the cancellation that stopped it, which would pass for a client that left
// (ADR 0050). The error reaches OnError with the original request, whose
// context is still live.
func TestTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var gotErr error
		h := AsHandler(Timeout(time.Minute)(func(_ http.ResponseWriter, r *http.Request) error {
			<-r.Context().Done()
			return fmt.Errorf("query: %w", r.Context().Err())
		}), func(w http.ResponseWriter, r *http.Request, err error) {
			gotErr = err
			if r.Context().Err() != nil {
				t.Error("OnError got a request whose context has ended")
			}
			w.WriteHeader(http.StatusInternalServerError)
		})

		start := time.Now()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

		assertTimedOut(t, gotErr)
		if gotErr != nil && !strings.Contains(gotErr.Error(), "query: ") {
			t.Errorf("got %q, want the handler's error in its text", gotErr)
		}
		if elapsed := time.Since(start); elapsed != time.Minute {
			t.Errorf("took %v, want %v", elapsed, time.Minute)
		}
	})
}

// assertTimedOut fails the test unless err is a deadline exceeded, and only
// that.
func assertTimedOut(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want only %v", err, context.DeadlineExceeded)
	}
}

// serve runs h behind a Timeout of a minute on a request with ctx, and
// returns its error.
func serve(ctx context.Context, h func(ctx context.Context) error) error {
	return Timeout(time.Minute)(func(_ http.ResponseWriter, r *http.Request) error {
		return h(r.Context())
	})(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil))
}

// A result that isn't the limit's doing passes as is, although the handler
// returns it after the limit: only a cancellation is taken for it.
func TestTimeout_OtherResults(t *testing.T) {
	t.Parallel()
	for _, want := range []error{nil, ErrNotFound, errors.New("failed")} {
		synctest.Test(t, func(t *testing.T) {
			err := serve(t.Context(), func(ctx context.Context) error {
				<-ctx.Done()
				return want
			})
			if err != want { //nolint:errorlint // Timeout must return the handler's error as is.
				t.Errorf("got %v, want %v", err, want)
			}
		})
	}
}

// A cancellation of the handler's own, within the limit, stays one.
func TestTimeout_OwnCancellation(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		err := serve(t.Context(), func(context.Context) error { return context.Canceled })
		if err != context.Canceled { //nolint:errorlint // Timeout must return the handler's error as is.
			t.Errorf("got %v, want %v", err, context.Canceled)
		}
	})
}

// Whichever ends the context first says why the handler failed: the client
// that leaves, though the limit passes before the handler returns, or the
// limit, though the client leaves before it returns.
func TestTimeout_ClientLeaves(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name       string
		leaveAfter time.Duration
		timedOut   bool
	}{
		{"before the limit", time.Minute - 1, false},
		{"after the limit", time.Minute + 1, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ctx, leave := context.WithCancel(t.Context())
				defer leave()
				time.AfterFunc(tt.leaveAfter, leave)
				err := serve(ctx, func(ctx context.Context) error {
					<-ctx.Done()
					time.Sleep(time.Hour)
					return ctx.Err()
				})
				if tt.timedOut {
					assertTimedOut(t, err)
				} else if !errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("got %v, want only %v", err, context.Canceled)
				}
			})
		})
	}
}

// Once the limit is cleared, the context outlives it, and still ends when
// the client leaves, which passes for just that. Clearing again changes
// nothing.
func TestClearTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, leave := context.WithCancel(t.Context())
		defer leave()
		time.AfterFunc(time.Hour, leave)
		start := time.Now()
		err := serve(ctx, func(ctx context.Context) error {
			time.Sleep(time.Minute - 1)
			// On a context made from the request's, as a step passes on.
			derived, cancel := context.WithCancel(ctx)
			defer cancel()
			for range 2 {
				if err := ClearTimeout(derived); err != nil {
					t.Errorf("ClearTimeout: got %v, want nil", err)
				}
			}
			<-ctx.Done()
			return ctx.Err()
		})
		if elapsed := time.Since(start); elapsed != time.Hour {
			t.Errorf("the context ended after %v, want %v", elapsed, time.Hour)
		}
		if !errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got %v, want only %v", err, context.Canceled)
		}
	})
}

// Clearing a limit that has passed returns what ended the context: the
// timeout, each time, or the client that left before it.
func TestClearTimeout_TooLate(t *testing.T) {
	t.Parallel()
	t.Run("time ran out", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			err := serve(t.Context(), func(ctx context.Context) error {
				time.Sleep(time.Minute + 1)
				assertTimedOut(t, ClearTimeout(ctx))
				return ClearTimeout(ctx)
			})
			assertTimedOut(t, err)
		})
	})
	t.Run("the client left first", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			ctx, leave := context.WithCancel(t.Context())
			leave()
			err := serve(ctx, func(ctx context.Context) error {
				time.Sleep(time.Minute + 1)
				return ClearTimeout(ctx)
			})
			if !errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("got %v, want only %v", err, context.Canceled)
			}
		})
	})
}

func TestClearTimeout_NoLimit(t *testing.T) {
	t.Parallel()
	if err := ClearTimeout(t.Context()); err != nil {
		t.Errorf("got %v, want nil", err)
	}
}

// Behind a list that starts with the timeout, a background route that
// doesn't clear the limit is cut off once it has passed, and one that does
// runs on.
func TestTimeout_BackgroundRoute(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var gotErr error
		router := NewRouter(RouterConfig{
			OnError: func(w http.ResponseWriter, _ *http.Request, err error) {
				gotErr = err
				w.WriteHeader(http.StatusInternalServerError)
			},
			Routes:           []RouteMiddleware{passThrough},
			BackgroundRoutes: []RouteMiddleware{Timeout(time.Minute)},
		})
		// run waits for an hour, or until its context ends.
		run := func(w http.ResponseWriter, r *http.Request) error {
			select {
			case <-r.Context().Done():
				return r.Context().Err()
			case <-time.After(time.Hour):
				return NoContent(w, http.StatusNoContent)
			}
		}
		router.HandleBackgroundFunc("GET /forgets", run)
		router.HandleBackgroundFunc("GET /clears", func(w http.ResponseWriter, r *http.Request) error {
			if err := ClearTimeout(r.Context()); err != nil {
				return err
			}
			return run(w, r)
		})
		get := func(path string) (status int, took time.Duration) {
			start := time.Now()
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
			return rec.Code, time.Since(start)
		}

		if status, took := get("/clears"); status != http.StatusNoContent || took != time.Hour {
			t.Errorf("clears the limit: got %d after %v, want 204 after an hour", status, took)
		}
		if status, took := get("/forgets"); status != http.StatusInternalServerError || took != time.Minute {
			t.Errorf("doesn't clear the limit: got %d after %v, want 500 after a minute", status, took)
		}
		assertTimedOut(t, gotErr)
	})
}

func TestTimeout_Panics(t *testing.T) {
	t.Parallel()
	for _, limit := range []time.Duration{0, -1} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Timeout(%v) didn't panic", limit)
				}
			}()
			Timeout(limit)
		}()
	}
}
