//go:build unit

package clienterrors

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/ratelimit"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry/domain"
)

func keyed(t *testing.T) *ratelimit.Keyed {
	t.Helper()
	k, err := ratelimit.NewKeyed(ratelimit.Limit{Count: 1, Per: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// anonymous returns a request without a session from addr.
func anonymous(t *testing.T, addr string) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, domain.ClientErrorsPath, nil)
	r.RemoteAddr = addr
	return r
}

// of returns a request with a session of userID from addr.
func of(t *testing.T, userID, addr string) *http.Request {
	t.Helper()
	r := anonymous(t, addr)
	return r.WithContext(authn.WithSession(r.Context(), authn.Session{ID: "session-of-" + userID, UserID: userID}))
}

// A request with a session counts against its user, wherever it comes from;
// one without counts against its client network, an IPv6 address by its
// /64.
func TestByClient(t *testing.T) {
	t.Parallel()
	perUser, perNetwork := keyed(t), keyed(t)
	pick := ByClient(perUser, perNetwork)

	for _, tt := range []struct {
		name    string
		r       *http.Request
		limiter *ratelimit.Keyed
		key     string
	}{
		{"user", of(t, "user-1", "192.0.2.1:1"), perUser, "user-1"},
		{"user on another network", of(t, "user-1", "[2001:db8:1:2::1]:1"), perUser, "user-1"},
		{"IPv4 client", anonymous(t, "192.0.2.1:1"), perNetwork, "192.0.2.1"},
		{"IPv6 client", anonymous(t, "[2001:db8:1:2::1]:1"), perNetwork, "2001:db8:1:2::/64"},
		{"IPv6 client in the same /64", anonymous(t, "[2001:db8:1:2:ffff::3]:3"), perNetwork, "2001:db8:1:2::/64"},
		{"IPv6 client in another /64", anonymous(t, "[2001:db8:1:3::1]:1"), perNetwork, "2001:db8:1:3::/64"},
	} {
		k, key := pick(tt.r)
		if k != tt.limiter || key != tt.key {
			t.Errorf("%s: got %p, %q; want %p, %q", tt.name, k, key, tt.limiter, tt.key)
		}
	}
}

// The server-wide limit's episodes are logged at warn level, as one starts
// and as it ends with the number refused meanwhile.
func TestServerEpisodes(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	e := ServerEpisodes(slog.New(slog.NewJSONHandler(&logs, nil)))

	e.Refusing()
	e.Allowed(3)

	recs := records(t, &logs)
	type record struct {
		level, msg string
		refused    any
	}
	want := []record{
		{"WARN", "Client error reports refused by the server-wide limit", nil},
		{"WARN", "Client error reports allowed again by the server-wide limit", float64(3)},
	}
	if len(recs) != len(want) {
		t.Fatalf("records: got %d, want %d: %v", len(recs), len(want), recs)
	}
	for i, w := range want {
		got := record{recs[i]["level"].(string), recs[i]["msg"].(string), recs[i]["refused"]}
		if got != w {
			t.Errorf("record %d: got %+v, want %+v", i, got, w)
		}
	}
}
