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

func subscribe(t *testing.T, b *Broker, key string) *Subscription {
	t.Helper()
	s, err := b.Subscribe(key)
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
	if _, err := b.Subscribe("a"); !errors.Is(err, ErrClosed) {
		t.Errorf("Subscribe after Close: got %v, want ErrClosed", err)
	}
	b.Publish("a", []byte("2"))
	a.Close()
	b.Close()
}

// Subscribing, publishing and closing from many goroutines at once is safe
// (run with -race), and closes each subscription once.
func TestBroker_Concurrent(t *testing.T) {
	t.Parallel()
	b := NewBroker(1)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			s, err := b.Subscribe("a")
			if err != nil {
				return // The broker closed first.
			}
			for range 8 {
				b.Publish("a", []byte("x"))
			}
			s.Close()
		})
	}
	wg.Go(b.Close)
	wg.Wait()
}
