//go:build unit

package httpkit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type requestIDKey struct{}

// validID restates RequestID's rules independently of ValidRequestID.
var validID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

func TestRequestID(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		incoming []string // X-Request-Id values in order; nil sends none
		kept     bool
	}{
		{name: "valid kept", incoming: []string{"Client-1.2_x"}, kept: true},
		{name: "missing generated", incoming: nil},
		{name: "slash replaced", incoming: []string{"client/id"}},
		{name: "space replaced", incoming: []string{"client id"}},
		{name: "non-ASCII letter replaced", incoming: []string{"clïent"}},
		{name: "1 character kept", incoming: []string{"a"}, kept: true},
		{name: "128 characters kept", incoming: []string{strings.Repeat("a", 128)}, kept: true},
		{name: "129 characters replaced", incoming: []string{strings.Repeat("a", 129)}},
		{name: "first valid header kept", incoming: []string{"first", "second"}, kept: true},
		{name: "first invalid header replaced", incoming: []string{"first/id", "second"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var withIDGot, nextGot string
			withID := func(ctx context.Context, id string) context.Context {
				withIDGot = id
				return context.WithValue(ctx, requestIDKey{}, id)
			}
			next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				nextGot, _ = r.Context().Value(requestIDKey{}).(string)
			})
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			for _, id := range tc.incoming {
				r.Header.Add("X-Request-Id", id)
			}
			rec := httptest.NewRecorder()
			RequestID(withID)(next).ServeHTTP(rec, r)

			got := rec.Header().Get("X-Request-Id")
			if got != withIDGot || got != nextGot {
				t.Fatalf("response %q, withID %q, next %q; want all equal", got, withIDGot, nextGot)
			}
			if tc.kept {
				if got != tc.incoming[0] {
					t.Fatalf("ID %q, want incoming %q kept", got, tc.incoming[0])
				}
				return
			}
			if !validID.MatchString(got) || slices.Contains(tc.incoming, got) {
				t.Fatalf("ID %q, want a valid generated ID other than %q", got, tc.incoming)
			}
		})
	}
}
