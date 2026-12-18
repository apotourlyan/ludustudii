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

// message is a type of event or question as a declaration names it: its
// key, its zero value, and a test of whether a value is of the type, so
// Check can tell two types declaring one key apart.
type message struct {
	key  string
	zero Keyed
	is   func(v Keyed) bool
}

// messageOf names the type M.
func messageOf[M Keyed]() message {
	var zero M
	return message{
		key:  zero.DispatchKey(),
		zero: zero,
		is:   func(v Keyed) bool { _, ok := v.(M); return ok },
	}
}

// answerType names a type of answer: its zero value, and a test of whether
// a value is of the type.
type answerType struct {
	zero any
	is   func(v any) bool
}

// answerOf names the type A.
func answerOf[A any]() answerType {
	var zero A
	return answerType{
		zero: zero,
		is:   func(v any) bool { _, ok := v.(A); return ok },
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
	msg message
}

// EventOf names the event type E.
func EventOf[E Keyed]() Event {
	return Event{msg: messageOf[E]()}
}

// String returns the event's key.
func (e Event) String() string {
	return e.msg.key
}

// Subscription binds a handler to a type of event, as a service declares it
// subscribes to it.
type Subscription struct {
	msg    message
	handle func(ctx context.Context, event Keyed) error
}

// On binds h to the events of type E, which is inferred from h. An event
// of E's key that isn't an E, such as a pointer to one, fails h's type
// assertion: Publish recovers the panic and logs it.
func On[E Keyed](h func(ctx context.Context, e E) error) Subscription {
	return Subscription{
		msg: messageOf[E](),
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
	msg    message
	answer answerType
}

// QuestionOf names the question type Q, answered with A.
func QuestionOf[Q Keyed, A any]() Question {
	return Question{msg: messageOf[Q](), answer: answerOf[A]()}
}

// String returns the question's key and its answer's type, such as
// "identity.is_session_active, answered with contract.IsSessionActiveAnswer".
func (q Question) String() string {
	return fmt.Sprintf("%s, answered with %T", q.msg.key, q.answer.zero)
}

// Answer binds an answerer to a type of question, as a service declares it
// answers it.
type Answer struct {
	msg    message
	answer answerType
	handle func(ctx context.Context, q Keyed) (any, error)
}

// Answering binds h to the questions of type Q, answered with A, which
// are inferred from h. A question of Q's key that isn't a Q, such as a
// pointer to one, fails h's type assertion: Ask recovers the panic and
// returns it as an error.
func Answering[Q Keyed, A any](h func(ctx context.Context, q Q) (A, error)) Answer {
	return Answer{
		msg:    messageOf[Q](),
		answer: answerOf[A](),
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

// subscriber is a registered subscription and the service it's of.
type subscriber struct {
	service string
	handle  func(ctx context.Context, event Keyed) error
}

// answerer is a registered answer and the service it's of.
type answerer struct {
	service string
	answer  answerType
	handle  func(ctx context.Context, q Keyed) (any, error)
}

// askers are the services that ask a question for one type of answer.
type askers struct {
	answer   answerType
	services []string
}

// declared is the first type declared under a key, and the service that
// declared it.
type declared struct {
	zero    Keyed
	service string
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
	types       map[string]declared
	conflicts   []string // keys declared by two types, as Check reports them
	publishers  map[string][]string
	subscribers map[string][]subscriber
	answerers   map[string][]answerer
	askers      map[string][]askers // by answer type, in registration order
}

// New returns a Dispatcher that logs to log.
func New(log *slog.Logger) *Dispatcher {
	return &Dispatcher{
		log:         log,
		types:       map[string]declared{},
		publishers:  map[string][]string{},
		subscribers: map[string][]subscriber{},
		answerers:   map[string][]answerer{},
		askers:      map[string][]askers{},
	}
}

// RegisterEvents registers the events each of services publishes. It panics
// once the dispatcher is checked.
func (d *Dispatcher) RegisterEvents(services ...PublishesEvents) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.mustBeOpen("RegisterEvents")
	for _, s := range services {
		name := serviceName(s)
		for _, e := range s.Publishes() {
			d.declare(name, e.msg)
			if !slices.Contains(d.publishers[e.msg.key], name) {
				d.publishers[e.msg.key] = append(d.publishers[e.msg.key], name)
			}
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
			d.declare(name, sub.msg)
			d.subscribers[sub.msg.key] = append(d.subscribers[sub.msg.key],
				subscriber{service: name, handle: sub.handle})
		}
	}
}

// RegisterAnswers registers the answers of each of services. It panics once
// the dispatcher is checked.
func (d *Dispatcher) RegisterAnswers(services ...AnswersQuestions) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.mustBeOpen("RegisterAnswers")
	for _, s := range services {
		name := serviceName(s)
		for _, a := range s.Answers() {
			d.declare(name, a.msg)
			d.answerers[a.msg.key] = append(d.answerers[a.msg.key],
				answerer{service: name, answer: a.answer, handle: a.handle})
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
			d.declare(name, q.msg)
			d.addAsker(q.msg.key, q.answer, name)
		}
	}
}

// addAsker records that service asks the question key for an answer of
// answer's type.
func (d *Dispatcher) addAsker(key string, answer answerType, service string) {
	groups := d.askers[key]
	for i := range groups {
		if g := &groups[i]; g.answer.is(answer.zero) {
			if !slices.Contains(g.services, service) {
				g.services = append(g.services, service)
			}
			return
		}
	}
	d.askers[key] = append(groups, askers{answer: answer, services: []string{service}})
}

// declare records that service declares m. The first type declared under
// a key keeps it; a later declaration of another type under it is a
// conflict, which Check reports.
func (d *Dispatcher) declare(service string, m message) {
	first, ok := d.types[m.key]
	if !ok {
		d.types[m.key] = declared{zero: m.zero, service: service}
		return
	}
	if m.is(first.zero) {
		return
	}
	conflict := fmt.Sprintf("dispatch: key %s is declared for %T by %s, and for %T by %s",
		m.key, first.zero, first.service, m.zero, service)
	if !slices.Contains(d.conflicts, conflict) {
		d.conflicts = append(d.conflicts, conflict)
	}
}

// mustBeOpen panics, naming the method, once the dispatcher is sealed.
func (d *Dispatcher) mustBeOpen(method string) {
	if d.sealed.Load() {
		panic("dispatch: " + method + " after Check")
	}
}

// Check checks the registered graph: no two types declare the same key,
// every event subscribed to has a publisher, every question asked has an
// answerer, which answers with the type the askers expect, and no question
// has more than one answerer. It reports each key and each event and
// question that breaks it, joined when several do. When the graph holds,
// it logs it once at info, each event with the services that publish and
// subscribe to it, and each question with the services that answer and ask
// it, and seals the dispatcher: registering afterwards panics, and
// publishing and asking are allowed.
func (d *Dispatcher) Check() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	var errs []error
	for _, c := range d.conflicts {
		errs = append(errs, errors.New(c))
	}
	for _, key := range slices.Sorted(maps.Keys(d.subscribers)) {
		if len(d.publishers[key]) == 0 {
			errs = append(errs, fmt.Errorf("dispatch: event %s is subscribed to by %s, and no service publishes it",
				key, strings.Join(d.subscriberNames(key), ", ")))
		}
	}
	for _, key := range slices.Sorted(maps.Keys(d.answerers)) {
		if names := d.answererNames(key); len(names) > 1 {
			errs = append(errs, fmt.Errorf("dispatch: question %s is answered by %s, and needs exactly one answerer",
				key, strings.Join(names, ", ")))
		}
	}
	for _, key := range slices.Sorted(maps.Keys(d.askers)) {
		answerers := d.answerers[key]
		for _, g := range d.askers[key] {
			names := strings.Join(g.services, ", ")
			switch {
			case len(answerers) == 0:
				errs = append(errs, fmt.Errorf("dispatch: question %s is asked by %s, and no service answers it",
					key, names))
			case len(answerers) == 1 && !g.answer.is(answerers[0].answer.zero):
				errs = append(errs, fmt.Errorf("dispatch: question %s is asked by %s for an answer of %T, and answered with %T",
					key, names, g.answer.zero, answerers[0].answer.zero))
			}
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	d.sealed.Store(true)
	d.logGraph()
	return nil
}

// logGraph logs every event a service publishes, with the services that
// publish and subscribe to it, and every question a service answers, with
// the services that answer and ask it.
func (d *Dispatcher) logGraph() {
	events := make([]slog.Attr, 0, len(d.publishers))
	for _, key := range slices.Sorted(maps.Keys(d.publishers)) {
		events = append(events, slog.Group(key,
			slog.Any("published_by", d.publishers[key]),
			slog.Any("subscribed_by", d.subscriberNames(key)),
		))
	}
	questions := make([]slog.Attr, 0, len(d.answerers))
	for _, key := range slices.Sorted(maps.Keys(d.answerers)) {
		askers := []string{}
		for _, g := range d.askers[key] {
			askers = append(askers, g.services...)
		}
		questions = append(questions, slog.Group(key,
			slog.Any("answered_by", d.answererNames(key)),
			slog.Any("asked_by", askers),
		))
	}
	d.log.LogAttrs(context.Background(), slog.LevelInfo, "Service interactions checked",
		slog.Attr{Key: "events", Value: slog.GroupValue(events...)},
		slog.Attr{Key: "questions", Value: slog.GroupValue(questions...)})
}

// answererNames returns the services that answer the question key, in the
// order they were registered.
func (d *Dispatcher) answererNames(key string) []string {
	names := []string{}
	for _, a := range d.answerers[key] {
		names = append(names, a.service)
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
	if err := s.handle(ctx, event); err != nil {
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
	if !slices.ContainsFunc(d.askers[key], func(g askers) bool { return g.answer.is(answer.zero) }) {
		panic(fmt.Sprintf("dispatch: Ask of %s for an answer of %T, which no service declared it asks", key, answer.zero))
	}
	// Check made sure an asked question has exactly one answerer, which
	// answers with the type its askers declared.
	a := d.answerers[key][0]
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
