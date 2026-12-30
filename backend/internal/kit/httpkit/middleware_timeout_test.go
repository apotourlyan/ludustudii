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

// The context of the steps after Timeout ends once the limit has passed. A
// handler that waits past it fails with a deadline exceeded, which reaches
// OnError with the original request, whose context is still live.
func TestTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var gotErr error
		h := AsHandler(Timeout(time.Minute)(func(_ http.ResponseWriter, r *http.Request) error {
			<-r.Context().Done()
			return r.Context().Err()
		}), func(w http.ResponseWriter, r *http.Request, err error) {
			gotErr = err
			if r.Context().Err() != nil {
				t.Error("OnError got a request whose context has ended")
			}
			w.WriteHeader(http.StatusInternalServerError)
		})

		start := time.Now()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

		if !errors.Is(gotErr, context.DeadlineExceeded) {
			t.Errorf("OnError got %v, want %v", gotErr, context.DeadlineExceeded)
		}
		if elapsed := time.Since(start); elapsed != time.Minute {
			t.Errorf("took %v, want %v", elapsed, time.Minute)
		}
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
