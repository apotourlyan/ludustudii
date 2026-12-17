// Package dispatch carries every interaction between services (ADR 0066):
// the events a service publishes, delivered to each service that subscribes
// to them, and the questions a service asks, answered by the one service
// that answers them. Events, questions and answers are plain types from the
// contract package of the service that publishes or answers them, and are
// told apart by their types.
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
	"path"
	"reflect"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// Publisher publishes events. *Dispatcher is the only one; a service takes
// it in New to publish.
type Publisher interface {
	// Publish delivers event to every subscriber of its type.
	Publish(ctx context.Context, event any)
}

// Event names an event's type, as a service declares that it publishes it.
type Event struct {
	typ reflect.Type
}

// EventOf names the event type E.
func EventOf[E any]() Event {
	return Event{typ: reflect.TypeFor[E]()}
}

// Subscription binds a handler to a type of event, as a service declares it
// subscribes to it.
type Subscription struct {
	typ    reflect.Type
	handle func(ctx context.Context, event any) error
}

// On binds h to the events of type E, which is inferred from h.
func On[E any](h func(ctx context.Context, e E) error) Subscription {
	return Subscription{
		typ: reflect.TypeFor[E](),
		handle: func(ctx context.Context, event any) error {
			// Publish delivers to the subscribers of an event's own type.
			return h(ctx, event.(E))
		},
	}
}

// Asker asks questions, through Ask. Its method is unexported, so only
// *Dispatcher implements it; a service takes it in New to ask.
type Asker interface {
	ask(ctx context.Context, q Question, v any) (any, error)
}

// Question names a type of question and the type of its answer, as a
// service declares it asks it.
type Question struct {
	question, answer reflect.Type
}

// QuestionOf names the question type Q, answered with A.
func QuestionOf[Q, A any]() Question {
	return Question{question: reflect.TypeFor[Q](), answer: reflect.TypeFor[A]()}
}

// Answer binds an answerer to a type of question, as a service declares it
// answers it.
type Answer struct {
	question, answer reflect.Type
	handle           func(ctx context.Context, q any) (any, error)
}

// Answering binds h to the questions of type Q, answered with A, which
// are inferred from h.
func Answering[Q, A any](h func(ctx context.Context, q Q) (A, error)) Answer {
	return Answer{
		question: reflect.TypeFor[Q](),
		answer:   reflect.TypeFor[A](),
		handle: func(ctx context.Context, q any) (any, error) {
			// Ask asks the answerer of a question's own type.
			return h(ctx, q.(Q))
		},
	}
}

// Ask asks q of its one answerer, through a, and returns the answerer's
// answer or its error, which the asker handles. The answerer gets ctx
// without its cancellation. A panicking answerer is logged at error with
// its stack, and its panic returned as an error. Ask panics before the
// dispatcher is checked, and for a question no service declared it asks
// with an answer of type A: both are wiring mistakes.
func Ask[Q, A any](ctx context.Context, a Asker, q Q) (A, error) {
	answer, err := a.ask(ctx, QuestionOf[Q, A](), q)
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
	handle  func(ctx context.Context, event any) error
}

// answerer is a registered answer and the service it's of.
type answerer struct {
	service string
	answer  reflect.Type
	handle  func(ctx context.Context, q any) (any, error)
}

// Dispatcher delivers events and questions between services. Register the
// services' declarations, then call Check before publishing or asking.
// Only internal/app, and the tests that wire services as it does, hold
// one.
type Dispatcher struct {
	log *slog.Logger

	// mu serializes registration and Check. Once sealed is set, the maps
	// are only read, so Publish and Ask need no lock.
	mu          sync.Mutex
	sealed      atomic.Bool
	publishers  map[reflect.Type][]string
	subscribers map[reflect.Type][]subscriber
	answerers   map[reflect.Type][]answerer // by question type
	askers      map[Question][]string
}

// New returns a Dispatcher that logs to log.
func New(log *slog.Logger) *Dispatcher {
	return &Dispatcher{
		log:         log,
		publishers:  map[reflect.Type][]string{},
		subscribers: map[reflect.Type][]subscriber{},
		answerers:   map[reflect.Type][]answerer{},
		askers:      map[Question][]string{},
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
			if !slices.Contains(d.publishers[e.typ], name) {
				d.publishers[e.typ] = append(d.publishers[e.typ], name)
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
			d.subscribers[sub.typ] = append(d.subscribers[sub.typ], subscriber{service: name, handle: sub.handle})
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
			d.answerers[a.question] = append(d.answerers[a.question],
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
			if !slices.Contains(d.askers[q], name) {
				d.askers[q] = append(d.askers[q], name)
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

// Check checks the registered graph: every event subscribed to has a
// publisher, every question asked has an answerer, which answers with the
// type the askers expect, and no question has more than one answerer. It
// reports each event and question that breaks it, joined when several do.
// When the graph holds, it logs it once at info, each event with the
// services that publish and subscribe to it, and each question with the
// services that answer and ask it, and seals the dispatcher: registering
// afterwards panics, and publishing and asking are allowed.
func (d *Dispatcher) Check() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	var errs []error
	for _, typ := range sortedTypes(d.subscribers) {
		if len(d.publishers[typ]) == 0 {
			errs = append(errs, fmt.Errorf("dispatch: event %s is subscribed to by %s, and no service publishes it",
				typeName(typ), strings.Join(d.subscriberNames(typ), ", ")))
		}
	}
	for _, typ := range sortedTypes(d.answerers) {
		if names := d.answererNames(typ); len(names) > 1 {
			errs = append(errs, fmt.Errorf("dispatch: question %s is answered by %s, and needs exactly one answerer",
				typeName(typ), strings.Join(names, ", ")))
		}
	}
	for _, q := range sortedQuestions(d.askers) {
		askers := strings.Join(d.askers[q], ", ")
		switch answerers := d.answerers[q.question]; {
		case len(answerers) == 0:
			errs = append(errs, fmt.Errorf("dispatch: question %s is asked by %s, and no service answers it",
				typeName(q.question), askers))
		case len(answerers) == 1 && answerers[0].answer != q.answer:
			errs = append(errs, fmt.Errorf("dispatch: question %s is asked by %s for an answer of %s, and answered with %s",
				typeName(q.question), askers, typeName(q.answer), typeName(answerers[0].answer)))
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
	for _, typ := range sortedTypes(d.publishers) {
		events = append(events, slog.Group(typeName(typ),
			slog.Any("published_by", d.publishers[typ]),
			slog.Any("subscribed_by", d.subscriberNames(typ)),
		))
	}
	questions := make([]slog.Attr, 0, len(d.answerers))
	for _, typ := range sortedTypes(d.answerers) {
		askers := []string{}
		for _, q := range sortedQuestions(d.askers) {
			if q.question == typ {
				askers = append(askers, d.askers[q]...)
			}
		}
		questions = append(questions, slog.Group(typeName(typ),
			slog.Any("answered_by", d.answererNames(typ)),
			slog.Any("asked_by", askers),
		))
	}
	d.log.LogAttrs(context.Background(), slog.LevelInfo, "Service interactions checked",
		slog.Attr{Key: "events", Value: slog.GroupValue(events...)},
		slog.Attr{Key: "questions", Value: slog.GroupValue(questions...)})
}

// answererNames returns the services that answer the question typ, in the
// order they were registered.
func (d *Dispatcher) answererNames(typ reflect.Type) []string {
	names := []string{}
	for _, a := range d.answerers[typ] {
		names = append(names, a.service)
	}
	return names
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

// Publish calls every subscriber of event's type, in the order they were
// registered, in the caller's goroutine, with ctx without its
// cancellation, so a client that leaves doesn't cut short what its
// request caused. An event without subscribers reaches none. A subscriber
// that returns an error or panics is logged at error, with the event's
// type, and the others still run: a subscriber can't fail the publisher.
// Publish panics before Check, and for an event no service declared it
// publishes: both are wiring mistakes.
func (d *Dispatcher) Publish(ctx context.Context, event any) {
	if !d.sealed.Load() {
		panic("dispatch: Publish before Check")
	}
	typ := reflect.TypeOf(event)
	if _, ok := d.publishers[typ]; !ok {
		panic("dispatch: Publish of " + typeName(typ) + ", which no service declared it publishes")
	}
	ctx = context.WithoutCancel(ctx)
	for _, s := range d.subscribers[typ] {
		d.deliver(ctx, typ, s, event)
	}
}

// deliver calls s with event, and logs its error or its panic, which it
// recovers.
func (d *Dispatcher) deliver(ctx context.Context, typ reflect.Type, s subscriber, event any) {
	defer func() {
		if v := recover(); v != nil {
			d.log.ErrorContext(ctx, "Subscriber panicked",
				"event", typeName(typ), "subscriber", s.service, "panic", v, "stack", string(debug.Stack()))
		}
	}()
	if err := s.handle(ctx, event); err != nil {
		d.log.ErrorContext(ctx, "Subscriber failed", "event", typeName(typ), "subscriber", s.service, "error", err)
	}
}

// ask returns the answer of q's one answerer to v, or its error. Ask calls
// it, so no other package can.
func (d *Dispatcher) ask(ctx context.Context, q Question, v any) (answer any, err error) {
	if !d.sealed.Load() {
		panic("dispatch: Ask before Check")
	}
	if _, ok := d.askers[q]; !ok {
		panic("dispatch: Ask of " + typeName(q.question) + " for an answer of " + typeName(q.answer) +
			", which no service declared it asks")
	}
	// Check made sure an asked question has exactly one answerer.
	a := d.answerers[q.question][0]
	ctx = context.WithoutCancel(ctx)
	defer func() {
		if p := recover(); p != nil {
			d.log.ErrorContext(ctx, "Answerer panicked",
				"question", typeName(q.question), "answerer", a.service, "panic", p, "stack", string(debug.Stack()))
			answer, err = nil, fmt.Errorf("dispatch: answerer %s of %s panicked: %v", a.service, typeName(q.question), p)
		}
	}()
	return a.handle(ctx, v)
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

// typeName names an event's type by the last two elements of its package
// path and its name, such as identity/contract.SessionDeleted, so two
// services' events of the same name stay apart.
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

// sortedQuestions returns m's keys sorted by the names of their question's
// and answer's types, so the graph is checked and logged in the same order
// every time.
func sortedQuestions(m map[Question][]string) []Question {
	qs := make([]Question, 0, len(m))
	for q := range m {
		qs = append(qs, q)
	}
	slices.SortFunc(qs, func(a, b Question) int {
		return strings.Compare(typeName(a.question)+" "+typeName(a.answer), typeName(b.question)+" "+typeName(b.answer))
	})
	return qs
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
