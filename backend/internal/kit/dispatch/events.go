package dispatch

import (
	"context"
	"runtime/debug"
)

// eventType is a type of event as a declaration names it: its key, its
// name, and a test of whether a value is of it.
type eventType struct {
	key  string
	name string
	is   func(v Keyed) bool
}

// eventOf names the type E.
func eventOf[E Keyed]() eventType {
	var zero E
	return eventType{
		key:  zero.DispatchKey(),
		name: typeName[E](),
		is:   func(v Keyed) bool { _, ok := v.(E); return ok },
	}
}

// Publisher publishes events. *Dispatcher is the only one; a service takes
// it in New to publish.
type Publisher interface {
	// Publish delivers event to every subscriber of its key.
	Publish(ctx context.Context, event Keyed)
}

// Event names a type of event, as a service declares that it publishes it.
type Event struct {
	typ eventType
}

// EventOf names the event type E.
func EventOf[E Keyed]() Event {
	return Event{typ: eventOf[E]()}
}

// String returns the event's key.
func (e Event) String() string {
	return e.typ.key
}

// Subscription binds a handler to a type of event, as a service declares it
// subscribes to it.
type Subscription struct {
	typ eventType
	// matches reports whether the owner's type, t, is the subscription's.
	matches func(t eventType) bool
	handle  func(ctx context.Context, event Keyed) error
}

// On binds h to the events of type E, which is inferred from h. An event
// of E's key that isn't an E, such as a pointer to one, fails h's type
// assertion: Publish recovers the panic and logs it.
func On[E Keyed](h func(ctx context.Context, e E) error) Subscription {
	return Subscription{
		typ:     eventOf[E](),
		matches: func(t eventType) bool { var zero E; return t.is(zero) },
		handle: func(ctx context.Context, event Keyed) error {
			return h(ctx, event.(E))
		},
	}
}

// publisher is the service that claimed an event's key, the one that
// publishes it, with the type subscribers must match.
type publisher struct {
	service string
	typ     eventType
}

// subscriber is a registered subscription and the service it's of.
type subscriber struct {
	service string
	sub     Subscription
}

// Publish calls every subscriber of event's key, in the order they were
// registered, in the caller's goroutine, with ctx without its
// cancellation: the event's change is already committed, so its
// subscribers finish even when the client has left, unlike an answerer,
// which stops with its asker. An event without subscribers reaches none.
// A subscriber that returns an error or panics is logged at error, with
// the event's key, and the others still run: a subscriber can't fail the
// publisher. A pointer to an event has its key too, so it reaches the
// subscribers, and each fails its type assertion, which is logged as a
// panic. Publish panics before Check, and for a nil event or one no
// service declared it publishes: each is a wiring mistake.
func (d *Dispatcher) Publish(ctx context.Context, event Keyed) {
	d.mustBeChecked("Publish")
	if event == nil {
		panic("dispatch: Publish of nil")
	}
	key := event.DispatchKey()
	if _, ok := d.publishers[key]; !ok {
		panic("dispatch: Publish of " + key + ", which no service declared it publishes")
	}
	ctx = context.WithoutCancel(ctx)
	for _, s := range d.subscribers[key] {
		d.deliver(ctx, key, s, event)
	}
}

// deliver calls s with event, and logs its error or its panic, which it
// recovers.
func (d *Dispatcher) deliver(ctx context.Context, key string, s subscriber, event Keyed) {
	defer func() {
		if v := recover(); v != nil {
			d.log.ErrorContext(ctx, "Subscriber panicked",
				"event", key, "subscriber", s.service, "panic", v, "stack", string(debug.Stack()))
		}
	}()
	if err := s.sub.handle(ctx, event); err != nil {
		d.log.ErrorContext(ctx, "Subscriber failed", "event", key, "subscriber", s.service, "error", err)
	}
}
