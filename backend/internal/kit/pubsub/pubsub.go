// Package pubsub holds subscriptions to encoded events, in memory, by key,
// such as a user's ID. It knows nothing of what the events are or who sends
// them, and runs no goroutines of its own.
package pubsub

import (
	"errors"
	"sync"
)

// ErrClosed is returned by Subscribe once the broker is closed.
var ErrClosed = errors.New("pubsub: broker closed")

// Broker holds the open subscriptions of each key. It is safe for
// concurrent use.
type Broker struct {
	mu     sync.Mutex
	subs   map[string]map[*Subscription]struct{}
	closed bool
}

// NewBroker returns a broker without subscriptions.
func NewBroker() *Broker {
	return &Broker{subs: map[string]map[*Subscription]struct{}{}}
}

// Subscription is a subscription to the events of its key, until it's
// closed.
type Subscription struct {
	broker *Broker
	key    string
	events chan []byte
}

// Subscribe returns a new subscription to the events of key, or ErrClosed
// once the broker is closed.
func (b *Broker) Subscribe(key string) (*Subscription, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, ErrClosed
	}
	s := &Subscription{broker: b, key: key, events: make(chan []byte)}
	if b.subs[key] == nil {
		b.subs[key] = map[*Subscription]struct{}{}
	}
	b.subs[key][s] = struct{}{}
	return s, nil
}

// Close closes every subscription, and makes Subscribe fail from then on.
func (b *Broker) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	for _, subs := range b.subs {
		for s := range subs {
			b.remove(s)
		}
	}
}

// Events returns the channel the subscription's events arrive on. It's
// closed when the subscription is: by Close or by the broker's Close.
func (s *Subscription) Events() <-chan []byte {
	return s.events
}

// Close ends the subscription and frees its place in the broker. Closing
// it again, or after the broker has, does nothing.
func (s *Subscription) Close() {
	s.broker.mu.Lock()
	defer s.broker.mu.Unlock()
	s.broker.remove(s)
}

// remove closes s and forgets it, unless it's already gone. The caller
// holds b.mu, so a subscription is closed only once.
func (b *Broker) remove(s *Subscription) {
	subs, ok := b.subs[s.key]
	if !ok {
		return
	}
	if _, ok := subs[s]; !ok {
		return
	}
	delete(subs, s)
	if len(subs) == 0 {
		delete(b.subs, s.key)
	}
	close(s.events)
}
