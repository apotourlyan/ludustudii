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
		tooLarge   bool
		entered    bool
	}{
		{"known at limit", `"abcdef"`, 8, false, true},
		{"known over limit", `"abcdefg"`, 9, true, false},
		{"unknown at limit", `"abcdef"`, -1, false, true},
		{"unknown over limit", `"abcdefg"`, -1, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			entered := false
			next := func(_ http.ResponseWriter, r *http.Request) error {
				entered = true
				var target string
				return BindJSON(r, &target)
			}
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(tc.body))
			r.ContentLength = tc.length
			r.Header.Set("Content-Type", "application/json")
			err := BodyLimit(8)(next)(httptest.NewRecorder(), r)
			if tooLarge := errors.Is(err, ErrPayloadTooLarge); tooLarge != tc.tooLarge || entered != tc.entered {
				t.Fatalf("error/entered: %v/%v, want payload too large %v, entered %v", err, entered, tc.tooLarge, tc.entered)
			}
			if !tc.tooLarge && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
