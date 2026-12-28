//go:build unit

package ratelimit

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

var start = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

// newKeyed returns a Keyed for l, failing the test if l is invalid.
func newKeyed(t *testing.T, l Limit) *Keyed {
	t.Helper()
	k, err := NewKeyed(l)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestNewKeyed(t *testing.T) {
	t.Parallel()

	for _, l := range []Limit{{1, time.Nanosecond}, {10, time.Minute}, {1_000_000, time.Second}} {
		if k, err := NewKeyed(l); err != nil || k == nil {
			t.Errorf("%v: got %v, %v; want a Keyed", l, k, err)
		}
	}

	for _, tt := range []struct {
		limit Limit
		want  []string
	}{
		{Limit{0, time.Minute}, []string{"validate limit: count: must be at least 1, got 0"}},
		{Limit{-1, time.Minute}, []string{"validate limit: count: must be at least 1, got -1"}},
		{Limit{1, 0}, []string{"validate limit: period: must be positive, got 0s"}},
		{Limit{1, -time.Second}, []string{"validate limit: period: must be positive, got -1s"}},
		{Limit{}, []string{
			"validate limit: count: must be at least 1, got 0",
			"validate limit: period: must be positive, got 0s",
		}},
	} {
		k, err := NewKeyed(tt.limit)
		if err == nil || k != nil {
			t.Errorf("%+v: got %v, %v; want an error", tt.limit, k, err)
			continue
		}
		if got := strings.Split(err.Error(), "\n"); strings.Join(got, "|") != strings.Join(tt.want, "|") {
			t.Errorf("%+v: got %q, want %q", tt.limit, got, tt.want)
		}
	}
}

func TestLimit_String(t *testing.T) {
	t.Parallel()

	if got, want := (Limit{Count: 10, Per: time.Minute}).String(), "10/1m0s"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestKeyed_Allow(t *testing.T) {
	t.Parallel()

	k := newKeyed(t, Limit{Count: 3, Per: time.Minute}) // a token every 20s
	for i := range 3 {
		if ok, _ := k.Allow("a", start); !ok {
			t.Fatalf("event %d refused within the burst", i+1)
		}
	}
	ok, wait := k.Allow("a", start)
	if ok || wait != 20*time.Second {
		t.Fatalf("over the burst: got %v, %v; want false, 20s", ok, wait)
	}

	// A refused event takes nothing: after 15s, 5s remain.
	if ok, wait := k.Allow("a", start.Add(15*time.Second)); ok || wait != 5*time.Second {
		t.Fatalf("after 15s: got %v, %v; want false, 5s", ok, wait)
	}
	if ok, _ := k.Allow("a", start.Add(20*time.Second)); !ok {
		t.Fatal("refused after one token refilled")
	}
	if ok, wait := k.Allow("a", start.Add(20*time.Second)); ok || wait != 20*time.Second {
		t.Fatalf("after taking the refilled token: got %v, %v; want false, 20s", ok, wait)
	}
}

// Each key has its own bucket: emptying one leaves the others full.
func TestKeyed_IndependentKeys(t *testing.T) {
	t.Parallel()

	k := newKeyed(t, Limit{Count: 2, Per: time.Minute})
	for range 2 {
		k.Allow("a", start)
	}
	if ok, _ := k.Allow("a", start); ok {
		t.Fatal("an empty bucket allowed an event")
	}
	for i := range 2 {
		if ok, _ := k.Allow("b", start); !ok {
			t.Fatalf("event %d of another key refused", i+1)
		}
	}
}

// The bucket refills at its rate up to its size, never beyond.
func TestKeyed_Refill(t *testing.T) {
	t.Parallel()

	k := newKeyed(t, Limit{Count: 2, Per: time.Minute}) // a token every 30s
	k.Allow("a", start)
	k.Allow("a", start)
	later := start.Add(time.Hour)
	for i := range 2 {
		if ok, _ := k.Allow("a", later); !ok {
			t.Fatalf("event %d refused after a full refill", i+1)
		}
	}
	if ok, wait := k.Allow("a", later); ok || wait != 30*time.Second {
		t.Fatalf("over the burst after an hour: got %v, %v; want false, 30s", ok, wait)
	}
}

// Wait times that aren't whole seconds come back exactly; rounding them up
// is the caller's.
func TestKeyed_WaitFraction(t *testing.T) {
	t.Parallel()

	k := newKeyed(t, Limit{Count: 3, Per: 10 * time.Second}) // a token every 3⅓s
	for range 3 {
		k.Allow("a", start)
	}
	_, wait := k.Allow("a", start)
	if wait < 3333*time.Millisecond || wait > 3334*time.Millisecond {
		t.Fatalf("wait: got %v, want about 3.333s", wait)
	}
}

// A call with a later time can refill the bucket between a refused call's
// check and its wait; the wait is then 0, not negative.
func TestKeyed_WaitNotNegative(t *testing.T) {
	t.Parallel()

	k := newKeyed(t, Limit{Count: 3, Per: 10 * time.Second})
	for range 3 {
		k.Allow("a", start)
	}
	later := start.Add(10 * time.Second)
	k.Allow("a", later) // refills to 3 and takes 1, leaving 2 as of later
	if got := wait(k.bucket("a", start), k.every, start); got != 0 {
		t.Fatalf("wait: got %v, want 0", got)
	}
}

// A new bucket is full whenever the clock starts, even at the zero time, and
// refills from its first use.
func TestKeyed_NewBucketFull(t *testing.T) {
	t.Parallel()

	for _, at := range []time.Time{{}, start, start.AddDate(100, 0, 0)} {
		k := newKeyed(t, Limit{Count: 3, Per: time.Minute}) // a token every 20s
		for i := range 3 {
			if ok, _ := k.Allow("a", at); !ok {
				t.Fatalf("%v: event %d of a new bucket refused", at, i+1)
			}
		}
		if ok, wait := k.Allow("a", at); ok || wait != 20*time.Second {
			t.Fatalf("%v: over the burst: got %v, %v; want false, 20s", at, ok, wait)
		}
	}
}

// Check never takes a token, and Take takes one only while there is one.
func TestKeyed_CheckAndTake(t *testing.T) {
	t.Parallel()

	k := newKeyed(t, Limit{Count: 2, Per: 10 * time.Minute}) // a token every 5m
	for range 5 {
		if ok, _ := k.Check("a", start); !ok {
			t.Fatal("check took a token")
		}
	}
	k.Take("a", start)
	if ok, _ := k.Check("a", start); !ok {
		t.Fatal("refused with a token left")
	}
	k.Take("a", start)
	ok, wait := k.Check("a", start)
	if ok || wait != 5*time.Minute {
		t.Fatalf("after two takes: got %v, %v; want false, 5m", ok, wait)
	}
	// Taking from an empty bucket doesn't push the refill back.
	k.Take("a", start)
	if ok, _ := k.Check("a", start.Add(5*time.Minute)); !ok {
		t.Fatal("refused once a token refilled")
	}
	// Check and Take share Allow's bucket.
	if ok, _ := k.Allow("a", start.Add(5*time.Minute)); !ok {
		t.Fatal("Allow refused the refilled token")
	}
	if ok, _ := k.Check("a", start.Add(5*time.Minute)); ok {
		t.Fatal("Check allowed after Allow took the last token")
	}
}

func TestKeyed_EvictsFullBuckets(t *testing.T) {
	t.Parallel()

	at := start.Add
	k := newKeyed(t, Limit{Count: 2, Per: time.Minute}) // a token every 30s

	// The first call sweeps; afterwards a sweep runs at most once a minute.
	k.Allow("a", at(0))              // full again at 30s
	k.Allow("b", at(0))              // empty, full again at 1m
	k.Allow("b", at(0))              //
	k.Allow("c", at(30*time.Second)) // full again at 1m
	if n := k.Len(); n != 3 {
		t.Fatalf("keys before a minute passed: got %d, want 3", n)
	}

	k.Allow("d", at(time.Minute)) // sweeps a, b and c, then adds d
	if n := k.Len(); n != 1 {
		t.Fatalf("keys after the sweep at 1m: got %d, want 1", n)
	}

	// The next sweep, at 2m, keeps a bucket still refilling.
	k.Allow("e", at(time.Minute))     // empty at 1m, full at 2m
	k.Allow("e", at(time.Minute))     //
	k.Allow("f", at(100*time.Second)) // empty at 1m40s, full at 2m40s
	k.Allow("f", at(100*time.Second)) //
	k.Allow("g", at(2*time.Minute))   // sweeps d and e, then adds g
	if n := k.Len(); n != 2 {
		t.Fatalf("keys after the sweep at 2m: got %d, want f and g", n)
	}
	// f kept its bucket, which has 2/3 of a token at 2m: the next is 10s
	// away, give or take the float arithmetic.
	if ok, wait := k.Allow("f", at(2*time.Minute)); ok || wait < 9999*time.Millisecond || wait > 10001*time.Millisecond {
		t.Errorf("a bucket still refilling: got %v, %v; want false, about 10s", ok, wait)
	}

	// A dropped key starts again with a full bucket.
	for i := range 2 {
		if ok, _ := k.Allow("b", at(2*time.Minute)); !ok {
			t.Fatalf("event %d of an evicted key was refused", i+1)
		}
	}
}

func TestKeyed_Concurrent(t *testing.T) {
	t.Parallel()

	k := newKeyed(t, Limit{Count: 100, Per: time.Hour})
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for i := range 8 {
		wg.Go(func() {
			for j := range 50 {
				now := start.Add(time.Duration(j) * time.Millisecond)
				if ok, _ := k.Allow("shared", now); ok {
					mu.Lock()
					allowed++
					mu.Unlock()
				}
				own := fmt.Sprintf("own-%d", i)
				k.Check(own, now)
				k.Take(own, now)
			}
		})
	}
	wg.Wait()
	if allowed != 100 {
		t.Errorf("allowed: got %d, want exactly the burst of 100", allowed)
	}
	if n := k.Len(); n != 9 {
		t.Errorf("keys: got %d, want 9", n)
	}
}
