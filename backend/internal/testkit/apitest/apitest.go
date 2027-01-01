// Package apitest builds the API surface for tests. Service API tests use it
// because a service must not import another service, even from its tests. It
// is apart from testkit because the services' store tests import testkit,
// which would then import them back.
package apitest

import (
	"database/sql"
	"log/slog"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/app/api"
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/ratelimit"
	"github.com/apotourlyan/ludustudii/internal/services/events"
	"github.com/apotourlyan/ludustudii/internal/services/identity"
	"github.com/apotourlyan/ludustudii/internal/services/lcards"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry"
	"github.com/apotourlyan/ludustudii/internal/testkit/identitytest"
)

// RequestTimeout is how long a request to the surface New and NewWith return
// may take, so long that no test reaches it.
const RequestTimeout = time.Minute

// Services are the services the API serves, and the dispatcher they talk
// through (ADR 0066). A test sets those it builds itself, from a
// configuration of its own, such as one with a low limit, and Build builds
// those left nil.
type Services struct {
	// Dispatcher is the dispatcher every service is built on, registered
	// with and checked on. A service the test builds itself must be built
	// on it: one built on another dispatcher panics when it publishes,
	// since that dispatcher is never checked. Build makes one, discarding
	// its logs, when it's nil.
	Dispatcher *dispatch.Dispatcher
	Identity   *identity.Service
	Lcards     *lcards.Service
	Telemetry  *telemetry.Service
	Events     *events.Service
}

// New returns the API surface with every service built on db as Build
// builds it, reporting handler errors to onError. It fails the test if a
// service can't be built or the dispatcher's check fails.
func New(t *testing.T, db *sql.DB, onError httpkit.ErrorHandler) *api.Surface {
	t.Helper()
	return NewWith(t, db, onError, Services{})
}

// NewWith returns the API surface with the services of s, and every other
// service built on db as Build builds it, reporting handler errors to
// onError.
func NewWith(t *testing.T, db *sql.DB, onError httpkit.ErrorHandler, s Services) *api.Surface {
	t.Helper()
	s = Build(t, db, s)
	return api.New(s.Identity, s.Lcards, s.Telemetry, s.Events, RequestTimeout, onError)
}

// Build returns s with every service it leaves nil built on db and on
// s.Dispatcher, or on a new dispatcher when that's nil: the identity service as
// identitytest.New builds it, the events service as Events builds it from
// EventsConfig, the learning cards service as Lcards builds it from
// LcardsConfig, and the telemetry service from TelemetryConfig, discarding its
// reports. It then registers the services' declarations on the dispatcher and
// checks it, as app.Run does, so every test that builds services through it
// checks their graph. It fails the test if a service can't be built or the
// check fails.
func Build(t *testing.T, db *sql.DB, s Services) Services {
	t.Helper()
	if s.Dispatcher == nil {
		s.Dispatcher = dispatch.New(slog.New(slog.DiscardHandler))
	}
	if s.Events == nil {
		s.Events = Events(t, s.Dispatcher.Asker(), EventsConfig())
	}
	if s.Identity == nil {
		s.Identity = identitytest.New(t, db, s.Dispatcher)
	}
	if s.Lcards == nil {
		s.Lcards = Lcards(t, db, s.Dispatcher, LcardsConfig())
	}
	if s.Telemetry == nil {
		s.Telemetry = Telemetry(t, slog.New(slog.DiscardHandler))
	}
	s.Dispatcher.RegisterEvents(s.Identity, s.Lcards)
	s.Dispatcher.RegisterSubscriptions(s.Events)
	s.Dispatcher.RegisterAnswers(s.Identity, s.Lcards)
	s.Dispatcher.RegisterQuestions(s.Events)
	if err := s.Dispatcher.Check(); err != nil {
		t.Fatal(err)
	}
	return s
}

// Events returns the events service built from cfg, asking through asker
// and logging nowhere, which is closed when the test ends, so no stream
// outlives it. It fails the test if the service can't be built.
func Events(t *testing.T, asker *dispatch.Asker, cfg events.Config) *events.Service {
	t.Helper()
	s, err := events.New(slog.New(slog.DiscardHandler), asker, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

// EventsConfig returns the configuration New builds the events service
// from, through Events: limits on the server's streams and a user's so
// generous that no test reaches them. Tests of a limit set a low one on the
// returned value.
func EventsConfig() events.Config {
	return events.Config{
		StreamLimit:        1_000_000,
		StreamLimitPerUser: 1_000_000,
	}
}

// Lcards returns the learning cards service on db, built from cfg, which
// publishes its events to the publisher events. It fails the test if the
// service can't be built.
func Lcards(t *testing.T, db *sql.DB, events dispatch.Publisher, cfg lcards.Config) *lcards.Service {
	t.Helper()
	s, err := lcards.New(db, events, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// LcardsConfig returns the configuration New builds the learning cards
// service from, through Lcards: a minute to answer a question.
func LcardsConfig() lcards.Config {
	return lcards.Config{OperationTimeout: time.Minute}
}

// Telemetry returns the telemetry service built from TelemetryConfig,
// writing reports to log. It fails the test if the service can't be built.
func Telemetry(t *testing.T, log *slog.Logger) *telemetry.Service {
	t.Helper()
	s, err := telemetry.New(log, TelemetryConfig())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TelemetryConfig returns the configuration of the telemetry service New
// and Telemetry build, with limits so generous that no test reaches them.
// Tests of a limit set a low one on the returned value.
func TelemetryConfig() telemetry.Config {
	generous := ratelimit.Limit{Count: 1_000_000, Per: time.Second}
	return telemetry.Config{
		ClientErrorsUserLimit:   generous,
		ClientErrorsIPLimit:     generous,
		ClientErrorsServerLimit: generous,
	}
}
