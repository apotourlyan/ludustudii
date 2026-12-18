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
// calls Check, which checks the graph and logs it: registering panics after
// a check passes, and publishing and asking before. A service holds only
// the roles it sends with, Publisher and Asker, never the Dispatcher.
//
// Delivery is synchronous, in the publisher's goroutine: the package runs
// no goroutines of its own.
package dispatch

import (
	"fmt"
	"log/slog"
	"path"
	"reflect"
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

// typeName names the type T as %T does, such as contract.SessionDeleted,
// interfaces included.
func typeName[T any]() string {
	return strings.TrimPrefix(fmt.Sprintf("%T", (*T)(nil)), "*")
}

// Dispatcher delivers events and questions between services, by their
// keys. Register the services' declarations, then call Check before
// publishing or asking. Only internal/app, and the tests that wire
// services as it does, hold one.
type Dispatcher struct {
	log *slog.Logger

	// mu serializes registration and Check. checked is set once Check
	// passes, and only then: registering panics after it, and publishing
	// and asking before it. From then on the maps are only read, so
	// Publish and Ask need no lock.
	mu          sync.Mutex
	checked     atomic.Bool
	publishers  map[string]publisher // each event's key's owner
	answerers   map[string]answerer  // each question's key's owner
	reclaimed   []string             // each key claimed again, as Check reports it
	subscribers map[string][]subscriber
	askers      map[string][]asker

	// asker is the one Asker the dispatcher hands out, through Asker.
	asker Asker
}

// New returns a Dispatcher that logs to log.
func New(log *slog.Logger) *Dispatcher {
	d := &Dispatcher{
		log:         log,
		publishers:  map[string]publisher{},
		answerers:   map[string]answerer{},
		subscribers: map[string][]subscriber{},
		askers:      map[string][]asker{},
	}
	d.asker = Asker{d: d}
	return d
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
