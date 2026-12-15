// Package pubsub fans out encoded events, in memory, to the subscriptions of a
// key, such as a user's ID. Each subscription also belongs to a group within
// its key, such as one of the user's sessions, so a group's subscriptions can
// be closed alone. It knows nothing of what the events are or who sends them,
// and runs no goroutines of its own: Publish delivers in the caller's
// goroutine, and never waits for a subscriber.
package pubsub

import (
	"errors"
	"sync"
)

// Errors Subscribe returns.
var (
	// ErrClosed is returned once the broker is closed.
	ErrClosed = errors.New("pubsub: broker closed")
	// ErrTotalLimit is returned when the broker has as many open
	// subscriptions, over every key, as its total limit allows.
	ErrTotalLimit = errors.New("pubsub: total subscription limit reached")
	// ErrLimit is returned for a key that has as many open subscriptions
	// as its limit allows.
	ErrLimit = errors.New("pubsub: subscription limit reached")
)

// Limits bound the open subscriptions Subscribe allows. A limit less than
// 1 refuses every subscription.
type Limits struct {
	// Total is how many subscriptions may be open over every key.
	Total int
	// PerKey is how many subscriptions of one key may be open.
	PerKey int
}

// Broker delivers each event published for a key to every open
// subscription of that key. It is safe for concurrent use.
type Broker struct {
	buffer int

	mu     sync.Mutex
	subs   map[string]map[*Subscription]struct{}
	open   int // the subscriptions in subs, over every key
	closed bool
}

// NewBroker returns a broker whose subscriptions each buffer up to buffer
// events. It panics when buffer is less than 1: a subscription that can't
// hold an event would be closed by the first one.
func NewBroker(buffer int) *Broker {
	if buffer < 1 {
		panic("pubsub.NewBroker: buffer is less than 1")
	}
	return &Broker{buffer: buffer, subs: map[string]map[*Subscription]struct{}{}}
}

// Subscription receives the events published for its key from the moment
// it's made, in the order they were published, until it's closed.
type Subscription struct {
	broker *Broker
	key    string
	group  string
	events chan []byte
}

// Subscribe returns a new subscription to the events of key, in group,
// within l. The total limit is checked first: Subscribe returns
// ErrTotalLimit while the broker has l.Total open subscriptions, and then
// ErrLimit while key has l.PerKey, whatever their groups. A closed
// subscription frees its place in both, however it was closed. Subscribe
// returns ErrClosed once the broker is closed.
func (b *Broker) Subscribe(key, group string, l Limits) (*Subscription, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, ErrClosed
	}
	if b.open >= l.Total {
		return nil, ErrTotalLimit
	}
	if len(b.subs[key]) >= l.PerKey {
		return nil, ErrLimit
	}
	s := &Subscription{broker: b, key: key, group: group, events: make(chan []byte, b.buffer)}
	if b.subs[key] == nil {
		b.subs[key] = map[*Subscription]struct{}{}
	}
	b.subs[key][s] = struct{}{}
	b.open++
	return s, nil
}

// Publish delivers event to every open subscription of key, without
// waiting for any of them: a subscription whose buffer is full is closed
// instead, so a subscriber that has stopped reading can't hold up the
// publisher. Every subscription gets the same slice, so neither the
// publisher nor a subscriber may change it. Publishing to a key without
// subscriptions, or after Close, does nothing.
func (b *Broker) Publish(key string, event []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for s := range b.subs[key] {
		select {
		case s.events <- event:
		default:
			b.remove(s)
		}
	}
}

// CloseGroup closes the subscriptions of key in group, and leaves key's
// others open. A group without subscriptions, or a closed broker, has
// nothing to close.
func (b *Broker) CloseGroup(key, group string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for s := range b.subs[key] {
		if s.group == group {
			b.remove(s)
		}
	}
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
// closed when the subscription is: by Close, by a Publish that found its
// buffer full, by CloseGroup, or by the broker's Close. Events published
// before then are still received first.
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
	b.open--
	close(s.events)
}
