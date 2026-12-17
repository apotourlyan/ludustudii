// Package dispatch carries every interaction between services (ADR 0066):
// the facts a service publishes, delivered to each service that subscribes
// to them. A fact is a plain type from the publishing service's contract
// package, and is delivered by its type.
//
// Each service declares what it publishes and what it subscribes to.
// internal/app registers the declarations on one Dispatcher, then calls
// Check, which checks the graph, logs it and seals the dispatcher. A
// service holds only the role it sends with, Publisher, never the
// Dispatcher.
//
// Delivery is synchronous, in the publisher's goroutine: the package runs
// no goroutines of its own.
package dispatch

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"reflect"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// Publisher publishes facts. *Dispatcher is the only one; a service takes
// it in New to publish.
type Publisher interface {
	// Publish delivers fact to every subscriber of its type.
	Publish(ctx context.Context, fact any)
}

// Event names a type of fact, as a service declares that it publishes it.
type Event struct {
	typ reflect.Type
}

// EventOf names the fact type E.
func EventOf[E any]() Event {
	return Event{typ: reflect.TypeFor[E]()}
}

// Subscription binds a handler to a type of fact, as a service declares it
// subscribes to it.
type Subscription struct {
	typ    reflect.Type
	handle func(ctx context.Context, fact any) error
}

// On binds h to the facts of type E, which is inferred from h.
func On[E any](h func(ctx context.Context, e E) error) Subscription {
	return Subscription{
		typ: reflect.TypeFor[E](),
		handle: func(ctx context.Context, fact any) error {
			// Publish delivers to the subscribers of a fact's own type.
			return h(ctx, fact.(E))
		},
	}
}

// PublishesEvents is a service that declares the facts it publishes.
type PublishesEvents interface {
	Publishes() []Event
}

// SubscribesToEvents is a service that declares the facts it subscribes
// to.
type SubscribesToEvents interface {
	Subscribes() []Subscription
}

// subscriber is a registered subscription and the service it's of.
type subscriber struct {
	service string
	handle  func(ctx context.Context, fact any) error
}

// Dispatcher delivers facts between services. Register the services'
// declarations, then call Check before publishing. Only internal/app, and
// the tests that wire services as it does, hold one.
type Dispatcher struct {
	log *slog.Logger

	// mu serializes registration and Check. Once sealed is set, the maps
	// are only read, so Publish needs no lock.
	mu          sync.Mutex
	sealed      atomic.Bool
	publishers  map[reflect.Type][]string
	subscribers map[reflect.Type][]subscriber
}

// New returns a Dispatcher that logs to log.
func New(log *slog.Logger) *Dispatcher {
	return &Dispatcher{
		log:         log,
		publishers:  map[reflect.Type][]string{},
		subscribers: map[reflect.Type][]subscriber{},
	}
}

// RegisterEvents registers the facts each of services publishes. It panics
// once the dispatcher is checked.
func (d *Dispatcher) RegisterEvents(services ...PublishesEvents) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.mustBeOpen("RegisterEvents")
	for _, s := range services {
		name := serviceName(s)
		for _, e := range s.Publishes() {
			if !slices.Contains(d.publishers[e.typ], name) {
				d.publishers[e.typ] = append(d.publishers[e.typ], name)
			}
		}
	}
}

// RegisterSubscriptions registers the subscriptions of each of services, in
// order: a fact's subscribers are called in the order they're registered.
// It panics once the dispatcher is checked.
func (d *Dispatcher) RegisterSubscriptions(services ...SubscribesToEvents) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.mustBeOpen("RegisterSubscriptions")
	for _, s := range services {
		name := serviceName(s)
		for _, sub := range s.Subscribes() {
			d.subscribers[sub.typ] = append(d.subscribers[sub.typ], subscriber{service: name, handle: sub.handle})
		}
	}
}

// mustBeOpen panics, naming the method, once the dispatcher is sealed.
func (d *Dispatcher) mustBeOpen(method string) {
	if d.sealed.Load() {
		panic("dispatch: " + method + " after Check")
	}
}

// Check checks the registered graph: every fact subscribed to has a
// publisher. It reports each fact that breaks it, joined when several do.
// When the graph holds, it logs it once at info, each fact with the
// services that publish and subscribe to it, and seals the dispatcher:
// registering afterwards panics, and publishing is allowed.
func (d *Dispatcher) Check() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	var errs []error
	for _, typ := range sortedTypes(d.subscribers) {
		if len(d.publishers[typ]) == 0 {
			errs = append(errs, fmt.Errorf("dispatch: fact %s is subscribed to by %s, and no service publishes it",
				typeName(typ), strings.Join(d.subscriberNames(typ), ", ")))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	d.sealed.Store(true)
	d.logGraph()
	return nil
}

// logGraph logs every fact a service publishes, with the services that
// publish and subscribe to it.
func (d *Dispatcher) logGraph() {
	facts := make([]slog.Attr, 0, len(d.publishers))
	for _, typ := range sortedTypes(d.publishers) {
		facts = append(facts, slog.Group(typeName(typ),
			slog.Any("published_by", d.publishers[typ]),
			slog.Any("subscribed_by", d.subscriberNames(typ)),
		))
	}
	d.log.LogAttrs(context.Background(), slog.LevelInfo, "Service interactions checked",
		slog.Attr{Key: "facts", Value: slog.GroupValue(facts...)})
}

// subscriberNames returns the services subscribed to typ, in the order
// they were registered.
func (d *Dispatcher) subscriberNames(typ reflect.Type) []string {
	names := []string{}
	for _, s := range d.subscribers[typ] {
		names = append(names, s.service)
	}
	return names
}

// Publish calls every subscriber of fact's type, in the order they were
// registered, in the caller's goroutine, with ctx without its
// cancellation, so a client that leaves doesn't cut short what its
// request caused. A fact without subscribers reaches none. A subscriber
// that returns an error or panics is logged at error, with the fact's
// type, and the others still run: a subscriber can't fail the publisher.
// Publish panics before Check, and for a fact no service declared it
// publishes: both are wiring mistakes.
func (d *Dispatcher) Publish(ctx context.Context, fact any) {
	if !d.sealed.Load() {
		panic("dispatch: Publish before Check")
	}
	typ := reflect.TypeOf(fact)
	if _, ok := d.publishers[typ]; !ok {
		panic("dispatch: Publish of " + typeName(typ) + ", which no service declared it publishes")
	}
	ctx = context.WithoutCancel(ctx)
	for _, s := range d.subscribers[typ] {
		d.deliver(ctx, typ, s, fact)
	}
}

// deliver calls s with fact, and logs its error or its panic, which it
// recovers.
func (d *Dispatcher) deliver(ctx context.Context, typ reflect.Type, s subscriber, fact any) {
	defer func() {
		if v := recover(); v != nil {
			d.log.ErrorContext(ctx, "Subscriber panicked",
				"fact", typeName(typ), "subscriber", s.service, "panic", v, "stack", string(debug.Stack()))
		}
	}()
	if err := s.handle(ctx, fact); err != nil {
		d.log.ErrorContext(ctx, "Subscriber failed", "fact", typeName(typ), "subscriber", s.service, "error", err)
	}
}

// serviceName names the service v is: the last element of its type's
// package path, such as identity for *identity.Service.
func serviceName(v any) string {
	t := reflect.TypeOf(v)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.PkgPath() == "" {
		return fmt.Sprintf("%T", v)
	}
	return path.Base(t.PkgPath())
}

// typeName names a fact's type by the last two elements of its package
// path and its name, such as identity/contract.SessionDeleted, so two
// services' facts of the same name stay apart.
func typeName(t reflect.Type) string {
	if t == nil {
		return "nil"
	}
	pkg := t.PkgPath()
	if pkg == "" || t.Name() == "" {
		return t.String()
	}
	if dir := path.Dir(pkg); dir != "." {
		pkg = path.Base(dir) + "/" + path.Base(pkg)
	}
	return pkg + "." + t.Name()
}

// sortedTypes returns m's keys sorted by typeName, so the graph is checked
// and logged in the same order every time.
func sortedTypes[V any](m map[reflect.Type]V) []reflect.Type {
	types := make([]reflect.Type, 0, len(m))
	for t := range m {
		types = append(types, t)
	}
	slices.SortFunc(types, func(a, b reflect.Type) int { return strings.Compare(typeName(a), typeName(b)) })
	return types
}
