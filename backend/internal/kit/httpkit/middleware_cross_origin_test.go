//go:build unit

package httpkit

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The rules that decide what is cross-origin are http.CrossOriginProtection's;
// these cases check only that a denial reaches onError and a pass reaches next.
func TestCrossOriginProtection(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name         string
		secFetchSite string
		denied       bool
	}{
		{name: "cross-site POST", secFetchSite: "cross-site", denied: true},
		{name: "same-origin POST", secFetchSite: "same-origin", denied: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var gotErr error
			reached := false
			h := CrossOriginProtection(func(w http.ResponseWriter, _ *http.Request, err error) {
				gotErr = err
				w.WriteHeader(StatusCode(err))
			})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				reached = true
				w.WriteHeader(http.StatusNoContent)
			}))
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com/api/x", nil)
			r.Header.Set("Sec-Fetch-Site", tt.secFetchSite)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)

			if tt.denied {
				if reached || rec.Code != http.StatusForbidden || !errors.Is(gotErr, ErrCrossOriginRequest) {
					t.Errorf("got status %d, reached %v, error %v; want 403 cross_origin_request", rec.Code, reached, gotErr)
				}
				return
			}
			if !reached || rec.Code != http.StatusNoContent || gotErr != nil {
				t.Errorf("got status %d, reached %v, error %v; want it passed", rec.Code, reached, gotErr)
			}
		})
	}
}
