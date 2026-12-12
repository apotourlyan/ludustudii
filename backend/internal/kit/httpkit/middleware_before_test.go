//go:build unit

package httpkit

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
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
