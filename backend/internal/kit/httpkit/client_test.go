//go:build unit

package httpkit

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientNetwork(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ name, remote, want string }{
		{"IPv4", "192.0.2.1:1234", "192.0.2.1"},
		{"IPv4-mapped IPv6 keys as IPv4", "[::ffff:192.0.2.1]:1234", "192.0.2.1"},
		{"IPv6 keys by its /64", "[2001:db8:1:2:3:4:5:6]:443", "2001:db8:1:2::/64"},
		{"another address in the same /64", "[2001:db8:1:2:ffff:ffff:ffff:ffff]:443", "2001:db8:1:2::/64"},
		{"the neighbouring /64", "[2001:db8:1:3::1]:443", "2001:db8:1:3::/64"},
		{"zone dropped", "[fe80::1%eth0]:443", "fe80::/64"},
		{"unparseable", "192.0.2.1", "192.0.2.1"},
		{"empty", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			r.RemoteAddr = tt.remote
			// Headers are ignored, whatever they claim.
			r.Header.Set("X-Forwarded-For", "203.0.113.9")
			r.Header.Set("X-Real-Ip", "203.0.113.9")
			if got := ClientNetwork(r); got != tt.want {
				t.Errorf("ClientNetwork(%q): got %q, want %q", tt.remote, got, tt.want)
			}
		})
	}
}
