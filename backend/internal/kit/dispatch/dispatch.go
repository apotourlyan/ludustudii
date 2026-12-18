// Package dispatch carries every interaction between services (ADR 0066):
// the events a service publishes, delivered to each service that subscribes
// to them, and the questions a service asks, answered by the one service
// that answers them. Events, questions and answers are plain types from the
// contract package of the service that publishes or answers them. Each
// event and question names itself with a key (Keyed), which the dispatcher
// tells them apart by.
//
// Each service declares what it publishes, subscribes to, answers and
// asks. internal/app registers the declarations on one Dispatcher, then
// calls Check, which checks the graph, logs it and seals the dispatcher. A
// service holds only the roles it sends with, Publisher and Asker, never
// the Dispatcher.
//
// Delivery is synchronous, in the publisher's goroutine: the package runs
// no goroutines of its own.
package dispatch

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"path"
	"reflect"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// Keyed is an event or a question: a type of a contract that names itself.
type Keyed interface {
	// DispatchKey returns the name the dispatcher knows the type by,
	// "<service>.<name>" in snake case, such as identity.session_deleted:
	// the same for every value of the type, unique across services, and
	// never changed once published, since after the split it becomes the
	// event's topic or the question's method. It has a value receiver, so
	// the type's zero value gives it.
	DispatchKey() string
}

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

// questionType is a type of question as a declaration names it: its key,
// its name, a test of whether a value is of it, and its answer's type.
type questionType struct {
	key    string
	name   string
	is     func(v Keyed) bool
	answer answerType
}

// questionOf names the type Q, answered with A.
func questionOf[Q Keyed, A any]() questionType {
	var zero Q
	return questionType{
		key:    zero.DispatchKey(),
		name:   typeName[Q](),
		is:     func(v Keyed) bool { _, ok := v.(Q); return ok },
		answer: answerOf[A](),
	}
}

// answerType names a type of answer: its name, a test of whether a value
// is of it, and a test of whether another answerType names the same type.
type answerType struct {
	name    string
	is      func(v any) bool
	matches func(t answerType) bool
}

// answerOf names the type A.
func answerOf[A any]() answerType {
	return answerType{
		name:    typeName[A](),
		is:      func(v any) bool { _, ok := v.(A); return ok },
		matches: func(t answerType) bool { var zero A; return t.is(zero) },
	}
}

// typeName names the type T as %T does, such as contract.SessionDeleted,
// interfaces included.
func typeName[T any]() string {
	return strings.TrimPrefix(fmt.Sprintf("%T", (*T)(nil)), "*")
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

// Asker asks questions, through Ask. Its method is unexported, so only
// *Dispatcher implements it; a service takes it in New to ask.
type Asker interface {
	ask(ctx context.Context, q Keyed, answer answerType) (any, error)
}

// Question names a type of question and the type of its answer, as a
// service declares it asks it.
type Question struct {
	typ questionType
	// matches reports whether the owner's type, t, is the question's.
	matches func(t questionType) bool
}

// QuestionOf names the question type Q, answered with A.
func QuestionOf[Q Keyed, A any]() Question {
	return Question{
		typ:     questionOf[Q, A](),
		matches: func(t questionType) bool { var zero Q; return t.is(zero) },
	}
}

// String returns the question's key and its answer's type, such as
// "identity.is_session_active, answered with contract.IsSessionActiveAnswer".
func (q Question) String() string {
	return q.typ.key + ", answered with " + q.typ.answer.name
}

// Answer binds an answerer to a type of question, as a service declares it
// answers it.
type Answer struct {
	typ    questionType
	handle func(ctx context.Context, q Keyed) (any, error)
}

// Answering binds h to the questions of type Q, answered with A, which
// are inferred from h. A question of Q's key that isn't a Q, such as a
// pointer to one, fails h's type assertion: Ask recovers the panic and
// returns it as an error.
func Answering[Q Keyed, A any](h func(ctx context.Context, q Q) (A, error)) Answer {
	return Answer{
		typ: questionOf[Q, A](),
		handle: func(ctx context.Context, q Keyed) (any, error) {
			return h(ctx, q.(Q))
		},
	}
}

// Ask asks q of the one answerer of its key, through a, and returns the
// answerer's answer or its error, which the asker handles. The answerer
// gets ctx without its cancellation. A panicking answerer is logged at
// error with its stack, and its panic returned as an error, as is a q of
// the key that isn't of the answerer's type, such as a pointer to one. Ask
// panics before the dispatcher is checked, and for a question no service
// declared it asks with an answer of type A: both are wiring mistakes.
func Ask[Q Keyed, A any](ctx context.Context, a Asker, q Q) (A, error) {
	answer, err := a.ask(ctx, q, answerOf[A]())
	if err != nil {
		var zero A
		return zero, err
	}
	// Check made sure the answerer answers with A.
	return answer.(A), nil
}

// PublishesEvents is a service that declares the events it publishes.
type PublishesEvents interface {
	Publishes() []Event
}

// SubscribesToEvents is a service that declares the events it subscribes
// to.
type SubscribesToEvents interface {
	Subscribes() []Subscription
}

// AnswersQuestions is a service that declares the questions it answers.
type AnswersQuestions interface {
	Answers() []Answer
}

// AsksQuestions is a service that declares the questions it asks.
type AsksQuestions interface {
	Asks() []Question
}

// publisher is the service that claimed an event's key, the one that
// publishes it, with the type subscribers must match.
type publisher struct {
	service string
	typ     eventType
}

// answerer is the service that claimed a question's key, the one that
// answers it, with the type askers must match, and its handler.
type answerer struct {
	service string
	typ     questionType
	handle  func(ctx context.Context, q Keyed) (any, error)
}

// subscriber is a registered subscription and the service it's of.
type subscriber struct {
	service string
	sub     Subscription
}

// asker is a registered question and the service that asks it.
type asker struct {
	service string
	q       Question
}

// same reports whether a and b are one service asking one type of question
// for one type of answer.
func (a asker) same(b asker) bool {
	return a.service == b.service && a.q.matches(b.q.typ) && a.q.typ.answer.matches(b.q.typ.answer)
}

// Dispatcher delivers events and questions between services, by their
// keys. Register the services' declarations, then call Check before
// publishing or asking. Only internal/app, and the tests that wire
// services as it does, hold one.
type Dispatcher struct {
	log *slog.Logger

	// mu serializes registration and Check. Once sealed is set, the maps
	// are only read, so Publish and Ask need no lock.
	mu          sync.Mutex
	sealed      atomic.Bool
	publishers  map[string]publisher // each event's key's owner
	answerers   map[string]answerer  // each question's key's owner
	reclaimed   []string             // each key claimed again, as Check reports it
	subscribers map[string][]subscriber
	askers      map[string][]asker
}

// New returns a Dispatcher that logs to log.
func New(log *slog.Logger) *Dispatcher {
	return &Dispatcher{
		log:         log,
		publishers:  map[string]publisher{},
		answerers:   map[string]answerer{},
		subscribers: map[string][]subscriber{},
		askers:      map[string][]asker{},
	}
}

// RegisterEvents registers the events each of services publishes, claiming
// each event's key for the service: a key claimed again, by any service and
// with any type, is a conflict Check reports. It panics once the dispatcher
// is checked.
func (d *Dispatcher) RegisterEvents(services ...PublishesEvents) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.mustBeOpen("RegisterEvents")
	for _, s := range services {
		name := serviceName(s)
		for _, e := range s.Publishes() {
			if first, ok := d.publishers[e.typ.key]; ok {
				d.reclaimed = append(d.reclaimed, fmt.Sprintf("dispatch: event %s is published by %s, and again by %s",
					e.typ.key, first.service, name))
				continue
			}
			d.publishers[e.typ.key] = publisher{service: name, typ: e.typ}
		}
	}
}

// RegisterSubscriptions registers the subscriptions of each of services, in
// order: an event's subscribers are called in the order they're registered.
// It panics once the dispatcher is checked.
func (d *Dispatcher) RegisterSubscriptions(services ...SubscribesToEvents) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.mustBeOpen("RegisterSubscriptions")
	for _, s := range services {
		name := serviceName(s)
		for _, sub := range s.Subscribes() {
			d.subscribers[sub.typ.key] = append(d.subscribers[sub.typ.key], subscriber{service: name, sub: sub})
		}
	}
}

// RegisterAnswers registers the answers of each of services, claiming each
// question's key for the service: a key claimed again, by any service and
// with any type, is a conflict Check reports. It panics once the
// dispatcher is checked.
func (d *Dispatcher) RegisterAnswers(services ...AnswersQuestions) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.mustBeOpen("RegisterAnswers")
	for _, s := range services {
		name := serviceName(s)
		for _, a := range s.Answers() {
			if first, ok := d.answerers[a.typ.key]; ok {
				d.reclaimed = append(d.reclaimed, fmt.Sprintf("dispatch: question %s is answered by %s, and again by %s",
					a.typ.key, first.service, name))
				continue
			}
			d.answerers[a.typ.key] = answerer{service: name, typ: a.typ, handle: a.handle}
		}
	}
}

// RegisterQuestions registers the questions each of services asks. It
// panics once the dispatcher is checked.
func (d *Dispatcher) RegisterQuestions(services ...AsksQuestions) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.mustBeOpen("RegisterQuestions")
	for _, s := range services {
		name := serviceName(s)
		for _, q := range s.Asks() {
			a := asker{service: name, q: q}
			if !slices.ContainsFunc(d.askers[q.typ.key], a.same) {
				d.askers[q.typ.key] = append(d.askers[q.typ.key], a)
			}
		}
	}
}

// mustBeOpen panics, naming the method, once the dispatcher is sealed.
func (d *Dispatcher) mustBeOpen(method string) {
	if d.sealed.Load() {
		panic("dispatch: " + method + " after Check")
	}
}

// Check checks the registered graph: no key is claimed twice, as an event
// or a question or as both; every event subscribed to has a publisher, and
// every question asked an answerer, its key's owner, whose type is the
// subscription's or the question's, and whose answer is of the type the
// askers expect. It reports each key, event and question that breaks it,
// joined when several do. When the graph holds, it logs it once at info,
// each event with the service that publishes it and those that subscribe
// to it, and each question with the service that answers it and those
// that ask it, and seals the dispatcher: registering afterwards panics,
// and publishing and asking are allowed.
func (d *Dispatcher) Check() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	errs := slices.Clone(d.reclaimed)
	report := func(format string, args ...any) {
		if msg := fmt.Sprintf(format, args...); !slices.Contains(errs, msg) {
			errs = append(errs, msg)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(d.publishers)) {
		if a, ok := d.answerers[key]; ok {
			report("dispatch: key %s is published by %s as an event, and answered by %s as a question",
				key, d.publishers[key].service, a.service)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(d.subscribers)) {
		p, ok := d.publishers[key]
		if !ok {
			report("dispatch: event %s is subscribed to by %s, and no service publishes it",
				key, strings.Join(d.subscriberNames(key), ", "))
			continue
		}
		for _, s := range d.subscribers[key] {
			if !s.sub.matches(p.typ) {
				report("dispatch: event %s is subscribed to by %s as %s, and published by %s as %s",
					key, s.service, s.sub.typ.name, p.service, p.typ.name)
			}
		}
	}
	for _, key := range slices.Sorted(maps.Keys(d.askers)) {
		o, ok := d.answerers[key]
		if !ok {
			report("dispatch: question %s is asked by %s, and no service answers it",
				key, strings.Join(d.askerNames(key), ", "))
			continue
		}
		for _, a := range d.askers[key] {
			if !a.q.matches(o.typ) {
				report("dispatch: question %s is asked by %s as %s, and answered by %s as %s",
					key, a.service, a.q.typ.name, o.service, o.typ.name)
			}
			if !a.q.typ.answer.matches(o.typ.answer) {
				report("dispatch: question %s is asked by %s for an answer of %s, and answered with %s",
					key, a.service, a.q.typ.answer.name, o.typ.answer.name)
			}
		}
	}
	if len(errs) > 0 {
		joined := make([]error, len(errs))
		for i, msg := range errs {
			joined[i] = errors.New(msg)
		}
		return errors.Join(joined...)
	}
	d.sealed.Store(true)
	d.logGraph()
	return nil
}

// logGraph logs every event a service publishes, with the service that
// publishes it and those that subscribe to it, and every question a service
// answers, with the service that answers it and those that ask it.
func (d *Dispatcher) logGraph() {
	events := make([]slog.Attr, 0, len(d.publishers))
	for _, key := range slices.Sorted(maps.Keys(d.publishers)) {
		events = append(events, slog.Group(key,
			slog.Any("published_by", []string{d.publishers[key].service}),
			slog.Any("subscribed_by", d.subscriberNames(key)),
		))
	}
	questions := make([]slog.Attr, 0, len(d.answerers))
	for _, key := range slices.Sorted(maps.Keys(d.answerers)) {
		questions = append(questions, slog.Group(key,
			slog.Any("answered_by", []string{d.answerers[key].service}),
			slog.Any("asked_by", d.askerNames(key)),
		))
	}
	d.log.LogAttrs(context.Background(), slog.LevelInfo, "Service interactions checked",
		slog.Attr{Key: "events", Value: slog.GroupValue(events...)},
		slog.Attr{Key: "questions", Value: slog.GroupValue(questions...)})
}

// askerNames returns the services that ask the question key, each once,
// in the order they were registered.
func (d *Dispatcher) askerNames(key string) []string {
	names := []string{}
	for _, a := range d.askers[key] {
		if !slices.Contains(names, a.service) {
			names = append(names, a.service)
		}
	}
	return names
}

// subscriberNames returns the services subscribed to the event key, in the
// order they were registered.
func (d *Dispatcher) subscriberNames(key string) []string {
	names := []string{}
	for _, s := range d.subscribers[key] {
		names = append(names, s.service)
	}
	return names
}

// Publish calls every subscriber of event's key, in the order they were
// registered, in the caller's goroutine, with ctx without its
// cancellation, so a client that leaves doesn't cut short what its
// request caused. An event without subscribers reaches none. A subscriber
// that returns an error or panics is logged at error, with the event's
// key, and the others still run: a subscriber can't fail the publisher. A
// pointer to an event has its key too, so it reaches the subscribers, and
// each fails its type assertion, which is logged as a panic. Publish
// panics before Check, and for a nil event or one no service declared it
// publishes: each is a wiring mistake.
func (d *Dispatcher) Publish(ctx context.Context, event Keyed) {
	if !d.sealed.Load() {
		panic("dispatch: Publish before Check")
	}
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

// ask asks q of the one answerer of its key, and returns its answer, of
// answer's type, or its error. Ask calls it, so no other package can.
func (d *Dispatcher) ask(ctx context.Context, q Keyed, answer answerType) (_ any, err error) {
	if !d.sealed.Load() {
		panic("dispatch: Ask before Check")
	}
	key := q.DispatchKey()
	if !slices.ContainsFunc(d.askers[key], func(a asker) bool { return answer.matches(a.q.typ.answer) }) {
		panic("dispatch: Ask of " + key + " for an answer of " + answer.name + ", which no service declared it asks")
	}
	// Check made sure an asked question's key is owned by its answerer,
	// which answers with the type its askers declared.
	a := d.answerers[key]
	ctx = context.WithoutCancel(ctx)
	defer func() {
		if p := recover(); p != nil {
			d.log.ErrorContext(ctx, "Answerer panicked",
				"question", key, "answerer", a.service, "panic", p, "stack", string(debug.Stack()))
			err = fmt.Errorf("dispatch: answerer %s of %s panicked: %v", a.service, key, p)
		}
	}()
	return a.handle(ctx, q)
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
