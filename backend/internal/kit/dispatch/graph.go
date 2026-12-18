package dispatch

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
)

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

// RegisterEvents registers the events each of services publishes, claiming
// each event's key for the service: a key claimed again, by any service and
// with any type, is a conflict Check reports. It panics once the dispatcher
// is checked.
func (d *Dispatcher) RegisterEvents(services ...PublishesEvents) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.mustNotBeChecked("RegisterEvents")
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
	d.mustNotBeChecked("RegisterSubscriptions")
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
	d.mustNotBeChecked("RegisterAnswers")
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
	d.mustNotBeChecked("RegisterQuestions")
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

// mustNotBeChecked panics, naming the method, once Check has passed.
func (d *Dispatcher) mustNotBeChecked(method string) {
	if d.checked.Load() {
		panic("dispatch: " + method + " after Check")
	}
}

// mustBeChecked panics, naming the method, until Check has passed.
func (d *Dispatcher) mustBeChecked(method string) {
	if !d.checked.Load() {
		panic("dispatch: " + method + " before Check")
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
// that ask it, and marks the dispatcher checked: registering afterwards
// panics, and publishing and asking are allowed. A check that fails leaves
// it unchecked, so registering can go on and Check run again.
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
	d.checked.Store(true)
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
