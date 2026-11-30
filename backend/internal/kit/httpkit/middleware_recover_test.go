//go:build unit

package httpkit

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRecover_AbortHandler(t *testing.T) {
	t.Parallel()
	defer func() {
		if got := recover(); got != http.ErrAbortHandler { //nolint:errorlint // The HTTP server recognizes only the exact sentinel.
			t.Fatalf("panic: %v, want ErrAbortHandler", got)
		}
	}()
	h := Recover(func(http.ResponseWriter, *http.Request, error) { t.Fatal("abort was reported as an error") })(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
}
