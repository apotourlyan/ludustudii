//go:build unit

package httpkit

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/erresp"
)

func TestRequestErrorsRetainCause(t *testing.T) {
	t.Parallel()
	cause := errors.New("request failure")
	tests := []struct {
		name   string
		wrap   func(error) error
		status int
		code   string
	}{
		{"validation", Validation, http.StatusBadRequest, erresp.CodeValidation},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := fmt.Errorf("request: %w", tt.wrap(cause))
			if !errors.Is(err, cause) {
				t.Fatalf("cause lost: %v", err)
			}
			if !strings.Contains(err.Error(), cause.Error()) {
				t.Fatalf("cause missing from error text: %v", err)
			}
			typed, ok := errors.AsType[*StatusError](err)
			if !ok || StatusCode(err) != tt.status || typed.Response.Code != tt.code {
				t.Fatalf("error: %#v, want %d %s", typed, tt.status, tt.code)
			}
		})
	}
}

// TooManyRequests sends the wait in Retry-After as whole seconds, rounded up
// and at least 1.
func TestTooManyRequests(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		retryAfter time.Duration
		want       string
	}{
		{0, "1"},
		{-time.Second, "1"},
		{time.Millisecond, "1"},
		{time.Second, "1"},
		{time.Second + time.Nanosecond, "2"},
		{3333 * time.Millisecond, "4"},
		{15 * time.Minute, "900"},
	} {
		err := TooManyRequests(tt.retryAfter)
		se, ok := errors.AsType[*StatusError](err)
		if !ok || se.Code != http.StatusTooManyRequests || se.Response.Code != erresp.CodeTooManyRequests {
			t.Fatalf("%v: got %#v", tt.retryAfter, err)
		}
		if got := se.Header.Values("Retry-After"); len(got) != 1 || got[0] != tt.want {
			t.Errorf("%v: Retry-After %q, want %q", tt.retryAfter, got, tt.want)
		}
	}
}
