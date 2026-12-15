//go:build unit

package pubsub

import (
	"errors"
	"slices"
	"sync"
	"testing"
)

// received drains what s has buffered, and reports whether s is still
// open: a closed subscription's channel is closed once it's drained.
func received(s *Subscription) (events []string, open bool) {
	for {
		select {
		case e, ok := <-s.Events():
			if !ok {
				return events, false
			}
			events = append(events, string(e))
		default:
			return events, true
		}
	}
}

// noLimit is limits on subscriptions that no test reaches.
var noLimit = Limits{Total: 100, PerKey: 100}

func subscribe(t *testing.T, b *Broker, key string) *Subscription {
	t.Helper()
	s, err := b.Subscribe(key, "", noLimit)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func assertReceived(t *testing.T, s *Subscription, want []string, wantOpen bool) {
	t.Helper()
	got, open := received(s)
	if !slices.Equal(got, want) {
		t.Errorf("events: got %q, want %q", got, want)
	}
	if open != wantOpen {
		t.Errorf("open: got %v, want %v", open, wantOpen)
	}
}

func TestNewBroker_PanicsWithoutABuffer(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("NewBroker(0) didn't panic")
		}
	}()
	NewBroker(0)
}

// Each event reaches every subscription of its key, in order, and no
// other key's.
func TestBroker_FansOutByKey(t *testing.T) {
	t.Parallel()
	b := NewBroker(4)
	a1, a2, other := subscribe(t, b, "a"), subscribe(t, b, "a"), subscribe(t, b, "b")

	b.Publish("a", []byte("1"))
	b.Publish("a", []byte("2"))
	b.Publish("c", []byte("nobody's"))

	assertReceived(t, a1, []string{"1", "2"}, true)
	assertReceived(t, a2, []string{"1", "2"}, true)
	assertReceived(t, other, nil, true)
}

// A subscription receives only what's published after it's made.
func TestBroker_SubscriptionStartsEmpty(t *testing.T) {
	t.Parallel()
	b := NewBroker(4)
	b.Publish("a", []byte("before"))
	s := subscribe(t, b, "a")
	b.Publish("a", []byte("after"))
	assertReceived(t, s, []string{"after"}, true)
}

// A full buffer closes its subscription, after the events it holds, and
// leaves the others of the key open.
func TestBroker_FullBufferClosesOnlyItsSubscription(t *testing.T) {
	t.Parallel()
	b := NewBroker(2)
	slow, fast := subscribe(t, b, "a"), subscribe(t, b, "a")

	b.Publish("a", []byte("1"))
	assertReceived(t, fast, []string{"1"}, true)
	b.Publish("a", []byte("2"))
	b.Publish("a", []byte("3")) // slow's buffer holds 1 and 2: it's full.

	assertReceived(t, slow, []string{"1", "2"}, false)
	assertReceived(t, fast, []string{"2", "3"}, true)

	b.Publish("a", []byte("4"))
	assertReceived(t, fast, []string{"4"}, true)
}

func TestSubscription_Close(t *testing.T) {
	t.Parallel()
	b := NewBroker(4)
	s, other := subscribe(t, b, "a"), subscribe(t, b, "a")

	s.Close()
	s.Close() // Closing again does nothing.
	b.Publish("a", []byte("1"))

	assertReceived(t, s, nil, false)
	assertReceived(t, other, []string{"1"}, true)
}

// A key takes subscriptions up to its limit, and another key's don't count
// toward it. Closing one frees its place, whichever way it's closed.
func TestBroker_Subscribe_Limit(t *testing.T) {
	t.Parallel()
	b := NewBroker(1)
	limited := func(key string) (*Subscription, error) { return b.Subscribe(key, "", Limits{Total: 100, PerKey: 2}) }
	first, err := limited("a")
	if err != nil {
		t.Fatal(err)
	}
	full, err := limited("a")
	if err != nil {
		t.Fatal(err)
	}
	assertLimit := func(when string) {
		t.Helper()
		if _, err := limited("a"); !errors.Is(err, ErrLimit) {
			t.Fatalf("%s: got %v, want ErrLimit", when, err)
		}
	}
	assertLimit("at the limit")
	if _, err := limited("b"); err != nil {
		t.Fatalf("another key: %v", err)
	}

	first.Close()
	if _, err := limited("a"); err != nil {
		t.Fatalf("after Close: %v", err)
	}
	assertLimit("at the limit again")

	b.Publish("a", []byte("1"))
	b.Publish("a", []byte("2")) // Every buffer of "a" is full: both close.
	assertReceived(t, full, []string{"1"}, false)
	if _, err := limited("a"); err != nil {
		t.Fatalf("after a full buffer: %v", err)
	}

	if _, err := b.Subscribe("c", "", Limits{Total: 100}); !errors.Is(err, ErrLimit) {
		t.Errorf("limit 0: got %v, want ErrLimit", err)
	}
}

// The broker takes subscriptions up to its total limit, over every key.
// Closing one frees its place, whichever way it's closed.
func TestBroker_Subscribe_TotalLimit(t *testing.T) {
	t.Parallel()
	b := NewBroker(1)
	limits := Limits{Total: 2, PerKey: 100}
	subscribeTo := func(key string) (*Subscription, error) { return b.Subscribe(key, "", limits) }
	first, err := subscribeTo("a")
	if err != nil {
		t.Fatal(err)
	}
	full, err := subscribeTo("b")
	if err != nil {
		t.Fatal(err)
	}
	assertTotal := func(when string) {
		t.Helper()
		for _, key := range []string{"a", "c"} {
			if _, err := subscribeTo(key); !errors.Is(err, ErrTotalLimit) {
				t.Fatalf("%s, key %s: got %v, want ErrTotalLimit", when, key, err)
			}
		}
	}
	assertTotal("at the limit")

	first.Close()
	if _, err := subscribeTo("c"); err != nil {
		t.Fatalf("after Close: %v", err)
	}
	assertTotal("at the limit again")

	b.Publish("b", []byte("1"))
	b.Publish("b", []byte("2")) // full's buffer is full: it closes.
	assertReceived(t, full, []string{"1"}, false)
	if _, err := subscribeTo("d"); err != nil {
		t.Fatalf("after a full buffer: %v", err)
	}

	assertTotal("at the limit after a full buffer")
	b.CloseGroup("c", "")
	if _, err := subscribeTo("e"); err != nil {
		t.Fatalf("after CloseGroup: %v", err)
	}
	if _, err := NewBroker(1).Subscribe("a", "", Limits{PerKey: 100}); !errors.Is(err, ErrTotalLimit) {
		t.Errorf("total limit 0: got %v, want ErrTotalLimit", err)
	}
}

// The total limit is checked first: a key at its own limit, on a broker
// at its total limit, gets ErrTotalLimit.
func TestBroker_Subscribe_TotalLimitFirst(t *testing.T) {
	t.Parallel()
	b := NewBroker(1)
	limits := Limits{Total: 2, PerKey: 1}
	for _, key := range []string{"a", "b"} {
		if _, err := b.Subscribe(key, "", limits); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := b.Subscribe("a", "", limits); !errors.Is(err, ErrTotalLimit) {
		t.Errorf("got %v, want ErrTotalLimit", err)
	}
}

// CloseGroup closes the group's subscriptions of the key, after the events
// each holds, and frees their places. Another group of the key, and the
// same group of another key, stay open.
func TestBroker_CloseGroup(t *testing.T) {
	t.Parallel()
	b := NewBroker(4)
	subscribeTo := func(key, group string) *Subscription {
		t.Helper()
		s, err := b.Subscribe(key, group, Limits{Total: 100, PerKey: 2})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s1, s2 := subscribeTo("a", "1"), subscribeTo("a", "1")
	b.Publish("a", []byte("x"))
	b.CloseGroup("a", "1")
	assertReceived(t, s1, []string{"x"}, false)
	assertReceived(t, s2, []string{"x"}, false)

	other, otherKey := subscribeTo("a", "2"), subscribeTo("b", "1")
	b.CloseGroup("a", "1")
	b.CloseGroup("a", "3")
	b.Publish("a", []byte("y"))
	b.Publish("b", []byte("z"))
	assertReceived(t, other, []string{"y"}, true)
	assertReceived(t, otherKey, []string{"z"}, true)
	subscribeTo("a", "1") // The closed group's places are free.
}

// Close ends every subscription, after the events each holds, and refuses
// new ones. Publishing or closing a subscription after it does nothing.
func TestBroker_Close(t *testing.T) {
	t.Parallel()
	b := NewBroker(4)
	a, other := subscribe(t, b, "a"), subscribe(t, b, "b")
	b.Publish("a", []byte("1"))

	b.Close()

	assertReceived(t, a, []string{"1"}, false)
	assertReceived(t, other, nil, false)
	if _, err := b.Subscribe("a", "", noLimit); !errors.Is(err, ErrClosed) {
		t.Errorf("Subscribe after Close: got %v, want ErrClosed", err)
	}
	b.Publish("a", []byte("2"))
	b.CloseGroup("a", "")
	a.Close()
	b.Close()
}

// Subscribing, publishing and closing, a group or the broker, from many
// goroutines at once is safe (run with -race), and closes each
// subscription once.
func TestBroker_Concurrent(t *testing.T) {
	t.Parallel()
	b := NewBroker(1)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			s, err := b.Subscribe("a", "", Limits{Total: 6, PerKey: 4})
			if err != nil {
				return // The broker closed first, or is full.
			}
			for range 8 {
				b.Publish("a", []byte("x"))
			}
			s.Close()
		})
	}
	wg.Go(func() { b.CloseGroup("a", "") })
	wg.Go(b.Close)
	wg.Wait()
}
