//go:build unit

package httpkit

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The rules that decide what is cross-origin are http.CrossOriginProtection's;
// these cases check only that a denial is returned and a pass reaches next.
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

			reached := false
			h := CrossOriginProtection()(func(http.ResponseWriter, *http.Request) error {
				reached = true
				return nil
			})
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com/api/x", nil)
			r.Header.Set("Sec-Fetch-Site", tt.secFetchSite)
			err := h(httptest.NewRecorder(), r)

			if tt.denied {
				if reached || !errors.Is(err, ErrCrossOriginRequest) {
					t.Errorf("got reached %v, error %v; want cross_origin_request", reached, err)
				}
				return
			}
			if !reached || err != nil {
				t.Errorf("got reached %v, error %v; want it passed", reached, err)
			}
		})
	}
}
