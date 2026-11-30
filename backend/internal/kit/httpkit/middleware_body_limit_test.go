//go:build unit

package httpkit

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBodyLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body string
		length     int64
		status     int
		entered    bool
	}{
		{"known at limit", `"abcdef"`, 8, 200, true},
		{"known over limit", `"abcdefg"`, 9, 413, false},
		{"unknown at limit", `"abcdef"`, -1, 200, true},
		{"unknown over limit", `"abcdefg"`, -1, 413, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			entered := false
			onError := func(w http.ResponseWriter, _ *http.Request, err error) {
				if !errors.Is(err, ErrPayloadTooLarge) {
					t.Errorf("error: %v, want ErrPayloadTooLarge", err)
				}
				w.WriteHeader(StatusCode(err))
			}
			next := Adapt(func(w http.ResponseWriter, r *http.Request) error {
				entered = true
				var target string
				return BindJSON(r, &target)
			}, onError)
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(tc.body))
			r.ContentLength = tc.length
			r.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			BodyLimit(8, onError)(next).ServeHTTP(rec, r)
			if rec.Code != tc.status || entered != tc.entered {
				t.Fatalf("status/entered: %d/%v, want %d/%v", rec.Code, entered, tc.status, tc.entered)
			}
		})
	}
}
