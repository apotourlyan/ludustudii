//go:build unit

package clienterrors

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/ratelimit"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry/domain"
)

// t0 is the fake clock's start; tests pass later times explicitly.
var t0 = time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)

func keyed(t *testing.T, count int, per time.Duration) *ratelimit.Keyed {
	t.Helper()
	k, err := ratelimit.NewKeyed(ratelimit.Limit{Count: count, Per: per})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// generous is a limit no test reaches.
func generous(t *testing.T) *ratelimit.Keyed {
	t.Helper()
	return keyed(t, 1_000_000, time.Second)
}

// testLimits returns Limits from the limiters, logging JSON records to the
// returned buffer.
func testLimits(perUser, perNetwork, server *ratelimit.Keyed) (*Limits, *bytes.Buffer) {
	var logs bytes.Buffer
	return NewLimits(slog.New(slog.NewJSONHandler(&logs, nil)), perUser, perNetwork, server), &logs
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

func assertAllowed(t *testing.T, l *Limits, r *http.Request, now time.Time) {
	t.Helper()
	if ok, wait := l.Allow(r, now); !ok {
		t.Fatalf("refused at %v, wait %v; want allowed", now.Sub(t0), wait)
	}
}

func assertRefused(t *testing.T, l *Limits, r *http.Request, now time.Time, wait time.Duration) {
	t.Helper()
	ok, got := l.Allow(r, now)
	if ok {
		t.Fatalf("allowed at %v, want refused", now.Sub(t0))
	}
	if got != wait {
		t.Errorf("wait: got %v, want %v", got, wait)
	}
}

// A request with a session counts against its user, wherever it comes
// from, and not against its network.
func TestLimits_PerUser(t *testing.T) {
	t.Parallel()
	l, _ := testLimits(keyed(t, 2, time.Minute), keyed(t, 2, time.Minute), generous(t))

	assertAllowed(t, l, of(t, "alice", "192.0.2.1:1"), t0)
	assertAllowed(t, l, of(t, "alice", "198.51.100.1:1"), t0)
	assertRefused(t, l, of(t, "alice", "203.0.113.1:1"), t0, 30*time.Second)

	// Another user, and requests without a session, from the same network
	// are counted apart.
	assertAllowed(t, l, of(t, "bob", "192.0.2.1:1"), t0)
	assertAllowed(t, l, anonymous(t, "192.0.2.1:1"), t0)
	assertAllowed(t, l, anonymous(t, "192.0.2.1:1"), t0)

	// The bucket refills over the period.
	assertAllowed(t, l, of(t, "alice", "192.0.2.1:1"), t0.Add(30*time.Second))
}

// A request without a session counts against its client network: an IPv6
// address by its /64.
func TestLimits_PerNetwork(t *testing.T) {
	t.Parallel()
	l, _ := testLimits(generous(t), keyed(t, 2, time.Minute), generous(t))

	assertAllowed(t, l, anonymous(t, "[2001:db8:1:2::1]:1"), t0)
	assertAllowed(t, l, anonymous(t, "[2001:db8:1:2::2]:2"), t0)
	assertRefused(t, l, anonymous(t, "[2001:db8:1:2:ffff::3]:3"), t0, 30*time.Second)

	assertAllowed(t, l, anonymous(t, "[2001:db8:1:3::1]:1"), t0)
	// A user on the same network has a budget of their own.
	assertAllowed(t, l, of(t, "alice", "[2001:db8:1:2::1]:1"), t0)
}

// The server-wide limit counts every request, with a session or without.
func TestLimits_ServerWide(t *testing.T) {
	t.Parallel()
	l, _ := testLimits(generous(t), generous(t), keyed(t, 3, time.Minute))

	assertAllowed(t, l, anonymous(t, "192.0.2.1:1"), t0)
	assertAllowed(t, l, anonymous(t, "192.0.2.2:1"), t0)
	assertAllowed(t, l, of(t, "alice", "192.0.2.3:1"), t0)
	assertRefused(t, l, of(t, "bob", "192.0.2.4:1"), t0, 20*time.Second)
	assertRefused(t, l, anonymous(t, "192.0.2.5:1"), t0, 20*time.Second)

	assertAllowed(t, l, anonymous(t, "192.0.2.5:1"), t0.Add(20*time.Second))
}

// A request its own limit refuses takes no token from the server-wide one.
func TestLimits_RefusedByOwnUsesUpNeither(t *testing.T) {
	t.Parallel()
	l, _ := testLimits(keyed(t, 1, time.Hour), generous(t), keyed(t, 2, time.Hour))

	assertAllowed(t, l, of(t, "alice", "192.0.2.1:1"), t0)
	for range 5 {
		assertRefused(t, l, of(t, "alice", "192.0.2.1:1"), t0, time.Hour)
	}
	// The server-wide limit still has its second token.
	assertAllowed(t, l, of(t, "bob", "192.0.2.1:1"), t0)
	assertRefused(t, l, of(t, "carol", "192.0.2.1:1"), t0, 30*time.Minute)
}

// A request the server-wide limit refuses takes no token from its own.
func TestLimits_RefusedByServerUsesUpNeither(t *testing.T) {
	t.Parallel()
	l, _ := testLimits(keyed(t, 2, time.Hour), generous(t), keyed(t, 1, time.Minute))

	assertAllowed(t, l, of(t, "alice", "192.0.2.1:1"), t0)
	for range 5 {
		assertRefused(t, l, of(t, "bob", "192.0.2.1:1"), t0, time.Minute)
	}
	// Had the refusals counted, bob's two would be gone.
	assertAllowed(t, l, of(t, "bob", "192.0.2.1:1"), t0.Add(time.Minute))
	assertAllowed(t, l, of(t, "bob", "192.0.2.1:1"), t0.Add(2*time.Minute))
	// Two tokens taken and 2/30 of one refilled since: 28 minutes to go.
	assertRefused(t, l, of(t, "bob", "192.0.2.1:1"), t0.Add(3*time.Minute), 28*time.Minute)
}

// The server-wide limit logs one warning when it starts refusing and one
// info record with the count when it allows again, for each stretch of
// refusals; refusals by a request's own limit don't count.
func TestLimits_LogsStretchesOfServerRefusals(t *testing.T) {
	t.Parallel()
	l, logs := testLimits(keyed(t, 1, time.Hour), generous(t), keyed(t, 1, time.Minute))

	assertAllowed(t, l, of(t, "alice", "192.0.2.1:1"), t0)
	if logs.Len() != 0 {
		t.Fatalf("logged %s while allowing, want nothing", logs)
	}
	for _, user := range []string{"bob", "carol", "dave"} {
		assertRefused(t, l, of(t, user, "192.0.2.1:1"), t0, time.Minute)
	}
	// Refused by her own limit, alice never reaches the server-wide one.
	assertRefused(t, l, of(t, "alice", "192.0.2.1:1"), t0.Add(time.Minute), time.Hour-time.Minute)
	assertAllowed(t, l, of(t, "erin", "192.0.2.1:1"), t0.Add(time.Minute))
	assertRefused(t, l, of(t, "frank", "192.0.2.1:1"), t0.Add(time.Minute), time.Minute)
	assertRefused(t, l, of(t, "grace", "192.0.2.1:1"), t0.Add(time.Minute), time.Minute)
	assertAllowed(t, l, of(t, "heidi", "192.0.2.1:1"), t0.Add(2*time.Minute))

	recs := records(t, logs)
	type record struct {
		level, msg string
		refused    any
	}
	want := []record{
		{"WARN", "Client error reports refused by the server-wide limit", nil},
		{"INFO", "Client error reports allowed again by the server-wide limit", float64(3)},
		{"WARN", "Client error reports refused by the server-wide limit", nil},
		{"INFO", "Client error reports allowed again by the server-wide limit", float64(2)},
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

// Concurrent requests never pass on the same token: exactly the limit's
// count is allowed, and each refusal is counted once.
func TestLimits_Concurrent(t *testing.T) {
	t.Parallel()
	const requests, count = 200, 50
	l, logs := testLimits(generous(t), generous(t), keyed(t, count, time.Hour))

	var wg sync.WaitGroup
	allowed := make(chan struct{}, requests)
	for i := range requests {
		wg.Go(func() {
			r := of(t, "user-"+strconv.Itoa(i), "192.0.2.1:1")
			if ok, _ := l.Allow(r, t0); ok {
				allowed <- struct{}{}
			}
		})
	}
	wg.Wait()
	close(allowed)
	if got := len(allowed); got != count {
		t.Errorf("allowed: got %d, want %d", got, count)
	}

	assertAllowed(t, l, anonymous(t, "192.0.2.1:1"), t0.Add(time.Hour))
	recs := records(t, logs)
	if len(recs) != 2 || recs[1]["refused"] != float64(requests-count) {
		t.Errorf("records: got %v, want a warning and %d refused", recs, requests-count)
	}
}
