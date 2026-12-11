//go:build unit

package ratelimit

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// episodeLog records the calls of the Episodes it returns.
type episodeLog struct {
	refusing int
	allowed  []int64
}

func (e *episodeLog) hooks() Episodes {
	return Episodes{
		Refusing: func() { e.refusing++ },
		Allowed:  func(refused int64) { e.allowed = append(e.allowed, refused) },
	}
}

// newGlobal returns a Global for l with e, failing the test if l is invalid.
func newGlobal(t *testing.T, l Limit, e Episodes) *Global {
	t.Helper()
	g, err := NewGlobal(l, e)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// NewGlobal accepts what NewKeyed accepts and rejects the rest with the
// same errors.
func TestNewGlobal(t *testing.T) {
	t.Parallel()

	for _, l := range []Limit{{1, time.Nanosecond}, {10, time.Minute}, {1_000_000, time.Second}} {
		if g, err := NewGlobal(l, Episodes{}); err != nil || g == nil {
			t.Errorf("%v: got %v, %v; want a Global", l, g, err)
		}
	}

	for _, l := range []Limit{{0, time.Minute}, {-1, time.Minute}, {1, 0}, {1, -time.Second}, {}} {
		g, err := NewGlobal(l, Episodes{})
		if err == nil || g != nil {
			t.Errorf("%+v: got %v, %v; want an error", l, g, err)
			continue
		}
		if _, want := NewKeyed(l); err.Error() != want.Error() {
			t.Errorf("%+v: got %q, want %q", l, err, want)
		}
	}
}

func TestGlobal_Allow(t *testing.T) {
	t.Parallel()

	g := newGlobal(t, Limit{Count: 3, Per: time.Minute}, Episodes{}) // a token every 20s
	for i := range 3 {
		if ok, _ := g.Allow(start); !ok {
			t.Fatalf("event %d refused within the burst", i+1)
		}
	}
	if ok, wait := g.Allow(start); ok || wait != 20*time.Second {
		t.Fatalf("over the burst: got %v, %v; want false, 20s", ok, wait)
	}
	// A refused event takes nothing: after 15s, 5s remain.
	if ok, wait := g.Allow(start.Add(15 * time.Second)); ok || wait != 5*time.Second {
		t.Fatalf("after 15s: got %v, %v; want false, 5s", ok, wait)
	}
	if ok, _ := g.Allow(start.Add(20 * time.Second)); !ok {
		t.Fatal("refused after one token refilled")
	}
	if ok, wait := g.Allow(start.Add(20 * time.Second)); ok || wait != 20*time.Second {
		t.Fatalf("after taking the refilled token: got %v, %v; want false, 20s", ok, wait)
	}
}

// Refusing is called once as each episode of refusals starts, and Allowed
// once as it ends, with the number refused; neither while allowing.
func TestGlobal_Episodes(t *testing.T) {
	t.Parallel()

	var e episodeLog
	g := newGlobal(t, Limit{Count: 1, Per: time.Minute}, e.hooks())
	at := start.Add

	g.Allow(at(0))
	if e.refusing != 0 || len(e.allowed) != 0 {
		t.Fatalf("while allowing: got %+v, want no calls", e)
	}
	for range 3 {
		g.Allow(at(0))
	}
	if e.refusing != 1 || len(e.allowed) != 0 {
		t.Fatalf("during the first episode: got %+v, want one Refusing", e)
	}
	g.Allow(at(time.Minute)) // ends it
	g.Allow(at(time.Minute)) // starts the next
	g.Allow(at(time.Minute))
	g.Allow(at(2 * time.Minute)) // ends it
	g.Allow(at(3 * time.Minute)) // allowed, no episode to end

	if e.refusing != 2 {
		t.Errorf("Refusing: got %d calls, want 2", e.refusing)
	}
	if want := []int64{3, 2}; len(e.allowed) != len(want) || e.allowed[0] != want[0] || e.allowed[1] != want[1] {
		t.Errorf("Allowed: got %v, want %v", e.allowed, want)
	}
}

// Either hook may be nil.
func TestGlobal_NilHooks(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		e    Episodes
	}{
		{"both", Episodes{}},
		{"Refusing", Episodes{Allowed: func(int64) {}}},
		{"Allowed", Episodes{Refusing: func() {}}},
	} {
		g := newGlobal(t, Limit{Count: 1, Per: time.Minute}, tt.e)
		g.Allow(start)
		if ok, _ := g.Allow(start); ok {
			t.Errorf("nil %s: allowed past the burst", tt.name)
		}
		if ok, _ := g.Allow(start.Add(time.Minute)); !ok {
			t.Errorf("nil %s: refused after a refill", tt.name)
		}
	}
}

// Concurrent callers never pass on the same token, and the episodes account
// for every refusal: each that starts also ends, and the counts they end
// with add up to the events refused.
func TestGlobal_Concurrent(t *testing.T) {
	t.Parallel()

	const callers, calls, count = 8, 50, 100
	var refusing, allowedEpisodes, refusedInEpisodes atomic.Int64
	g := newGlobal(t, Limit{Count: count, Per: time.Hour}, Episodes{
		Refusing: func() { refusing.Add(1) },
		Allowed: func(refused int64) {
			allowedEpisodes.Add(1)
			refusedInEpisodes.Add(refused)
		},
	})

	var wg sync.WaitGroup
	var allowed, refused atomic.Int64
	for range callers {
		wg.Go(func() {
			for j := range calls {
				if ok, _ := g.Allow(start.Add(time.Duration(j) * time.Millisecond)); ok {
					allowed.Add(1)
				} else {
					refused.Add(1)
				}
			}
		})
	}
	wg.Wait()

	if got := allowed.Load() + refused.Load(); got != callers*calls {
		t.Errorf("allowed plus refused: got %d, want %d", got, callers*calls)
	}
	if got := allowed.Load(); got != count {
		t.Errorf("allowed: got %d, want exactly the burst of %d", got, count)
	}
	// Allowing after a refill ends the last episode.
	if ok, _ := g.Allow(start.Add(time.Hour)); !ok {
		t.Fatal("refused after a full refill")
	}
	if r, a := refusing.Load(), allowedEpisodes.Load(); r < 1 || r != a {
		t.Errorf("episodes: %d started and %d ended, want as many, at least 1", r, a)
	}
	if got := refusedInEpisodes.Load(); got != refused.Load() {
		t.Errorf("refused in episodes: got %d, want %d", got, refused.Load())
	}
}
