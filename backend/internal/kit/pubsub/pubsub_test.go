//go:build unit

package pubsub

import (
	"errors"
	"sync"
	"testing"
)

func subscribe(t *testing.T, b *Broker, key string) *Subscription {
	t.Helper()
	s, err := b.Subscribe(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// isClosed reports whether s's channel is closed.
func isClosed(s *Subscription) bool {
	select {
	case _, ok := <-s.Events():
		return !ok
	default:
		return false
	}
}

func TestSubscription_Close(t *testing.T) {
	t.Parallel()
	b := NewBroker()
	s, other := subscribe(t, b, "a"), subscribe(t, b, "a")

	s.Close()
	s.Close() // Closing again does nothing.

	if !isClosed(s) {
		t.Error("the closed subscription is open")
	}
	if isClosed(other) {
		t.Error("another subscription of the key closed")
	}
}

// Close ends every subscription and refuses new ones. Closing a
// subscription, or the broker, after it does nothing.
func TestBroker_Close(t *testing.T) {
	t.Parallel()
	b := NewBroker()
	a, other := subscribe(t, b, "a"), subscribe(t, b, "b")

	b.Close()

	if !isClosed(a) || !isClosed(other) {
		t.Error("a subscription is still open")
	}
	if _, err := b.Subscribe("a"); !errors.Is(err, ErrClosed) {
		t.Errorf("Subscribe after Close: got %v, want ErrClosed", err)
	}
	a.Close()
	b.Close()
}

// Subscribing and closing from many goroutines at once is safe (run with
// -race), and closes each subscription once.
func TestBroker_Concurrent(t *testing.T) {
	t.Parallel()
	b := NewBroker()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			s, err := b.Subscribe("a")
			if err != nil {
				return // The broker closed first.
			}
			s.Close()
		})
	}
	wg.Go(b.Close)
	wg.Wait()
}
