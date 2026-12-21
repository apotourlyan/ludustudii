// Package pubsub fans out encoded events, in memory, to the subscriptions of a
// key, such as a user's ID. Each subscription also belongs to a group within
// its key, such as one of the user's sessions, so a group's subscriptions can
// be closed alone, or ended after a last event of its own. It knows nothing of
// what the events are or who sends them, and runs no goroutines of its own:
// Publish delivers in the caller's goroutine, and never waits for a
// subscriber.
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
	// ErrKeyLimit is returned for a key that has as many open
	// subscriptions as its limit allows.
	ErrKeyLimit = errors.New("pubsub: key subscription limit reached")
)

// Options are what a broker is built with, fixed for its life.
type Options struct {
	// Buffer is how many events each subscription holds before it's
	// closed. Each also holds a place for the last event EndGroup gives
	// it, besides these.
	Buffer int
	// Total is how many subscriptions may be open over every key.
	Total int
	// PerKey is how many subscriptions of one key may be open.
	PerKey int
}

// Broker delivers each event published for a key to every open
// subscription of that key. It is safe for concurrent use.
type Broker struct {
	opts Options

	mu     sync.Mutex
	subs   map[string]map[*Subscription]struct{}
	open   int // the subscriptions in subs, over every key
	closed bool
}

// NewBroker returns a broker whose subscriptions each buffer up to
// o.Buffer events, with up to o.Total open at once and o.PerKey of one
// key. It reports each option less than 1, joined when several are: a
// subscription that can't hold an event would be closed by the first one,
// and a limit less than 1 would refuse every subscription.
func NewBroker(o Options) (*Broker, error) {
	var errs []error
	if o.Buffer < 1 {
		errs = append(errs, errors.New("pubsub: buffer must be positive"))
	}
	if o.Total < 1 {
		errs = append(errs, errors.New("pubsub: total limit must be positive"))
	}
	if o.PerKey < 1 {
		errs = append(errs, errors.New("pubsub: limit per key must be positive"))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &Broker{opts: o, subs: map[string]map[*Subscription]struct{}{}}, nil
}

// Subscription receives the events published for its key from the moment
// it's made, in the order they were published, until it's closed.
type Subscription struct {
	broker *Broker
	key    string
	group  string
	events chan []byte
}

// Subscribe returns a new subscription to the events of key, in group.
// The total limit is checked first: Subscribe returns ErrTotalLimit while
// the broker has Options.Total open subscriptions, and then ErrKeyLimit
// while key has Options.PerKey, whatever their groups. A closed
// subscription frees its place in both, however it was closed. Subscribe
// returns ErrClosed once the broker is closed.
func (b *Broker) Subscribe(key, group string) (*Subscription, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, ErrClosed
	}
	if b.open >= b.opts.Total {
		return nil, ErrTotalLimit
	}
	if len(b.subs[key]) >= b.opts.PerKey {
		return nil, ErrKeyLimit
	}
	// One more than the buffer: the last place is for EndGroup's final
	// event, which Publish never takes.
	s := &Subscription{broker: b, key: key, group: group, events: make(chan []byte, b.opts.Buffer+1)}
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
		// Only a subscriber's reads shorten the channel, and every send
		// holds b.mu, so the event fits if the buffer has room now.
		if len(s.events) < b.opts.Buffer {
			s.events <- event
		} else {
			b.remove(s)
		}
	}
}

// CloseGroup closes the subscriptions of key in group, after the events
// each already holds, and leaves key's others open. A group without
// subscriptions, or a closed broker, has nothing to close.
func (b *Broker) CloseGroup(key, group string) {
	b.closeGroup(key, group, nil)
}

// EndGroup closes the subscriptions of key in group as CloseGroup does,
// but each first receives final as its last event, behind those it already
// holds: it has a place for it, even with a full buffer. Every subscription
// gets the same slice, as Publish's do. final must not be nil: a nil final
// is a caller's mistake and panics, and CloseGroup is for closing without a
// last event.
func (b *Broker) EndGroup(key, group string, final []byte) {
	if final == nil {
		panic("pubsub: EndGroup needs a final event")
	}
	b.closeGroup(key, group, final)
}

// closeGroup closes the subscriptions of key in group, each after final
// unless it's nil, under b.mu.
func (b *Broker) closeGroup(key, group string, final []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for s := range b.subs[key] {
		if s.group != group {
			continue
		}
		if final != nil {
			// Publish leaves the last place free, so this never blocks.
			s.events <- final
		}
		b.remove(s)
	}
}

// Close closes every subscription, without a last event, and makes
// Subscribe fail from then on.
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
// buffer full, by CloseGroup or EndGroup, or by the broker's Close. Events
// published before then are still received first, and EndGroup's final
// event last.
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
