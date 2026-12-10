//go:build unit

package ratelimit

import (
	"testing"
	"time"
)

// Pick takes the token from the Keyed and key it chooses for the event,
// and from no other.
func TestPick_Allow(t *testing.T) {
	t.Parallel()

	byUser := newKeyed(t, Limit{Count: 1, Per: time.Minute})
	byNetwork := newKeyed(t, Limit{Count: 2, Per: time.Minute}) // a token every 30s
	type event struct{ user, network string }
	p := Pick[event](func(e event) (*Keyed, string) {
		if e.user != "" {
			return byUser, e.user
		}
		return byNetwork, e.network
	})

	if ok, _ := p.Allow(event{user: "u1", network: "n1"}, start); !ok {
		t.Fatal("first event of u1 refused")
	}
	if ok, wait := p.Allow(event{user: "u1", network: "n2"}, start); ok || wait != time.Minute {
		t.Fatalf("second event of u1: got %v, %v; want false, 1m", ok, wait)
	}
	// u1's events spent nothing of n1's bucket.
	for i := range 2 {
		if ok, _ := p.Allow(event{network: "n1"}, start); !ok {
			t.Fatalf("event %d of n1 refused", i+1)
		}
	}
	if ok, wait := p.Allow(event{network: "n1"}, start); ok || wait != 30*time.Second {
		t.Fatalf("third event of n1: got %v, %v; want false, 30s", ok, wait)
	}
	// Nor of u2's, which has a bucket of its own in byUser.
	if ok, _ := p.Allow(event{user: "u2", network: "n1"}, start); !ok {
		t.Fatal("first event of u2 refused")
	}
	if got, want := byUser.Len()+byNetwork.Len(), 3; got != want {
		t.Errorf("buckets: got %d, want %d", got, want)
	}
}
