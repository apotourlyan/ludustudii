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

// unexpectedError fails the test if the error handler runs.
func unexpectedError(t *testing.T) ErrorHandler {
	t.Helper()
	return func(_ http.ResponseWriter, _ *http.Request, err error) {
		t.Errorf("unexpected call to onError with %v", err)
	}
}

// The next handler gets the request f returns.
func TestBefore_ServesReturnedRequest(t *testing.T) {
	t.Parallel()

	f := func(r *http.Request) (*http.Request, error) {
		return r.WithContext(context.WithValue(r.Context(), beforeKey{}, "added")), nil
	}
	var got any
	h := Before(f, unexpectedError(t))(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = r.Context().Value(beforeKey{})
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if got != "added" {
		t.Errorf("next got context value %v, want %q", got, "added")
	}
}

// With an f that returns r unchanged, the next handler gets r itself.
func TestBefore_Unchanged(t *testing.T) {
	t.Parallel()

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	var got *http.Request
	h := Before(func(r *http.Request) (*http.Request, error) { return r, nil }, unexpectedError(t))(
		http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r }),
	)
	h.ServeHTTP(httptest.NewRecorder(), r)
	if got != r {
		t.Error("next got a request other than the original")
	}
}

// An error from f goes to onError as is, with the original request, and the
// next handler doesn't run.
func TestBefore_Error(t *testing.T) {
	t.Parallel()

	fErr := errors.New("f failed")
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	var (
		gotErr error
		gotReq *http.Request
	)
	onError := func(w http.ResponseWriter, r *http.Request, err error) {
		gotErr, gotReq = err, r
		w.WriteHeader(http.StatusInternalServerError)
	}
	ran := false
	h := Before(func(*http.Request) (*http.Request, error) { return nil, fErr }, onError)(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { ran = true }),
	)
	h.ServeHTTP(httptest.NewRecorder(), r)
	if ran {
		t.Error("next ran after an error")
	}
	if gotErr != fErr { //nolint:errorlint // onError must get f's error as is.
		t.Errorf("onError: got %v, want %v", gotErr, fErr)
	}
	if gotReq != r {
		t.Error("onError got a request other than the original")
	}
}
