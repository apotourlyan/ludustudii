//go:build unit

package httpkit

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
)

type beforeKey struct{}

// The next handler gets the request f returns.
func TestBefore_ServesReturnedRequest(t *testing.T) {
	t.Parallel()

	f := func(r *http.Request) (*http.Request, error) {
		return r.WithContext(context.WithValue(r.Context(), beforeKey{}, "added")), nil
	}
	var got any
	h := Before(f)(func(_ http.ResponseWriter, r *http.Request) error {
		got = r.Context().Value(beforeKey{})
		return nil
	})
	if err := h(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "added" {
		t.Errorf("next got context value %v, want %q", got, "added")
	}
}

// With an f that returns r unchanged, the next handler gets r itself, and
// its error is returned.
func TestBefore_Unchanged(t *testing.T) {
	t.Parallel()

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	nextErr := errors.New("next failed")
	var got *http.Request
	h := Before(func(r *http.Request) (*http.Request, error) { return r, nil })(
		func(_ http.ResponseWriter, r *http.Request) error {
			got = r
			return nextErr
		},
	)
	if err := h(httptest.NewRecorder(), r); err != nextErr { //nolint:errorlint // Before must return next's error as is.
		t.Errorf("got error %v, want next's %v", err, nextErr)
	}
	if got != r {
		t.Error("next got a request other than the original")
	}
}

// An error from f is returned as is, and the next handler doesn't run.
func TestBefore_Error(t *testing.T) {
	t.Parallel()

	fErr := errors.New("f failed")
	ran := false
	h := Before(func(*http.Request) (*http.Request, error) { return nil, fErr })(
		func(http.ResponseWriter, *http.Request) error {
			ran = true
			return nil
		},
	)
	err := h(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if ran {
		t.Error("next ran after an error")
	}
	if err != fErr { //nolint:errorlint // Before must return f's error as is.
		t.Errorf("got error %v, want %v", err, fErr)
	}
}

// The next handler's context keeps the values f added and outlives f's
// limit, without a deadline. It ends once the route is done.
func TestBeforeWithin_NextOutlivesLimit(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var got context.Context
		h := BeforeWithin(time.Minute, func(r *http.Request) (*http.Request, error) {
			time.Sleep(time.Minute - 1)
			return r.WithContext(context.WithValue(r.Context(), beforeKey{}, "added")), nil
		})(func(_ http.ResponseWriter, r *http.Request) error {
			got = r.Context()
			time.Sleep(time.Hour)
			if err := got.Err(); err != nil {
				t.Errorf("next's context ended with %v", err)
			}
			return nil
		})
		if err := h(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got == nil {
			t.Fatal("next didn't run")
		}
		if v := got.Value(beforeKey{}); v != "added" {
			t.Errorf("next got context value %v, want %q", v, "added")
		}
		if d, ok := got.Deadline(); ok {
			t.Errorf("next got deadline %v, want none", d)
		}
		if got.Err() == nil {
			t.Error("the context is still live once the route is done")
		}
	})
}

// An f that runs out of time fails with a deadline exceeded, never with the
// cancellation that stopped it, and the next handler doesn't run: whether f
// stops with its context, or returns a request after the limit all the same.
func TestBeforeWithin_Slow(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		f    RequestFunc
		took time.Duration
	}{
		{"stops with its context", func(r *http.Request) (*http.Request, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		}, time.Minute},
		{"ignores its context", func(r *http.Request) (*http.Request, error) {
			time.Sleep(time.Hour)
			return r, nil
		}, time.Hour},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				h := BeforeWithin(time.Minute, tt.f)(func(http.ResponseWriter, *http.Request) error {
					t.Error("next ran after the limit")
					return nil
				})
				start := time.Now()
				err := h(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
				if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
					t.Errorf("got error %v, want only %v", err, context.DeadlineExceeded)
				}
				if elapsed := time.Since(start); elapsed != tt.took {
					t.Errorf("took %v, want %v", elapsed, tt.took)
				}
			})
		})
	}
}

// A client that leaves while f runs gives f's cancellation, not a deadline
// exceeded.
func TestBeforeWithin_ClientLeaves(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, leave := context.WithCancel(t.Context())
		defer leave()
		time.AfterFunc(time.Second, leave)
		h := BeforeWithin(time.Minute, func(r *http.Request) (*http.Request, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		})(func(http.ResponseWriter, *http.Request) error {
			t.Error("next ran after the client left")
			return nil
		})
		err := h(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil))
		if !errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got error %v, want only %v", err, context.Canceled)
		}
	})
}

// An error f returns in time is returned as is, and the next handler doesn't
// run.
func TestBeforeWithin_Error(t *testing.T) {
	t.Parallel()

	fErr := errors.New("f failed")
	h := BeforeWithin(time.Hour, func(*http.Request) (*http.Request, error) { return nil, fErr })(
		func(http.ResponseWriter, *http.Request) error {
			t.Error("next ran after an error")
			return nil
		},
	)
	err := h(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if err != fErr { //nolint:errorlint // BeforeWithin must return f's error as is.
		t.Errorf("got error %v, want %v", err, fErr)
	}
}

func TestBeforeWithin_Panics(t *testing.T) {
	t.Parallel()
	for _, requestTimeout := range []time.Duration{0, -1} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("BeforeWithin(%v) didn't panic", requestTimeout)
				}
			}()
			BeforeWithin(requestTimeout, func(r *http.Request) (*http.Request, error) { return r, nil })
		}()
	}
}
