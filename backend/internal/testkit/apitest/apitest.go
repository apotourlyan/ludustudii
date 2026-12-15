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
	"github.com/apotourlyan/ludustudii/internal/infra/env"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	"github.com/apotourlyan/ludustudii/internal/kit/ratelimit"
	"github.com/apotourlyan/ludustudii/internal/services/events"
	eventsdomain "github.com/apotourlyan/ludustudii/internal/services/events/domain"
	"github.com/apotourlyan/ludustudii/internal/services/identity"
	"github.com/apotourlyan/ludustudii/internal/services/lcards"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry"
	"github.com/apotourlyan/ludustudii/internal/testkit/identitytest"
)

// Services are services a test builds itself, from a configuration of its
// own, such as one with a low limit, and the broker the services publish
// their events to, for a test that closes it itself. NewWith builds those
// left nil as New does.
type Services struct {
	Identity  *identity.Service
	Telemetry *telemetry.Service
	Events    *events.Service
	Broker    *pubsub.Broker
}

// New returns the API surface with every service built on db, the identity
// service as identitytest.New builds it, the telemetry service from
// TelemetryConfig, discarding its reports, and the events service from
// EventsConfig on a broker that Broker builds, which the learning cards
// service publishes to, and which the identity service reports deleted
// sessions to, reporting handler errors to onError. It fails the test if a
// service can't be built.
func New(t *testing.T, db *sql.DB, onError httpkit.ErrorHandler) *api.Surface {
	t.Helper()
	return NewWith(t, db, onError, Services{})
}

// NewWith returns the API surface with the services of s, and every other
// service built on db as New builds it, reporting handler errors to onError.
// An identity service of s's own reports its deleted sessions wherever it
// was built to.
func NewWith(t *testing.T, db *sql.DB, onError httpkit.ErrorHandler, s Services) *api.Surface {
	t.Helper()
	if s.Broker == nil {
		s.Broker = Broker(t)
	}
	if s.Events == nil {
		s.Events = Events(t, s.Broker)
	}
	if s.Identity == nil {
		s.Identity = identitytest.New(t, db, s.Events)
	}
	if s.Telemetry == nil {
		s.Telemetry = Telemetry(t, slog.New(slog.DiscardHandler))
	}
	return api.New(s.Identity, lcards.New(db, s.Broker), s.Telemetry, s.Events, onError)
}

// Broker returns a broker of events, with the buffer app.Run gives each
// stream, which is closed when the test ends, so no stream outlives it.
func Broker(t *testing.T) *pubsub.Broker {
	t.Helper()
	b := pubsub.NewBroker(eventsdomain.StreamBuffer)
	t.Cleanup(b.Close)
	return b
}

// Events returns the events service on b, built from EventsConfig. It
// fails the test if the service can't be built.
func Events(t *testing.T, b *pubsub.Broker) *events.Service {
	t.Helper()
	s, err := events.New(b, EventsConfig())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// EventsConfig returns the configuration of the events service New and
// Events build: app.Run's heartbeat interval and retry delay, the default
// write timeout, and limits on the server's streams and a user's so
// generous that no test reaches them. Tests of the heartbeat set a short
// interval on the returned value, and tests of a limit a low one.
func EventsConfig() events.Config {
	return events.Config{
		WriteTimeout:       env.DefaultAppWriteTimeout,
		HeartbeatInterval:  eventsdomain.HeartbeatInterval,
		RetryDelay:         eventsdomain.RetryDelay,
		StreamLimit:        1_000_000,
		StreamLimitPerUser: 1_000_000,
	}
}

// Telemetry returns the telemetry service built from TelemetryConfig,
// writing reports to log. It fails the test if the service can't be built.
func Telemetry(t *testing.T, log *slog.Logger) *telemetry.Service {
	t.Helper()
	s, err := telemetry.New(TelemetryConfig(log))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TelemetryConfig returns the configuration of the telemetry service New
// and Telemetry build, writing reports to log, with limits so generous that
// no test reaches them. Tests of a limit set a low one on the returned value.
func TelemetryConfig(log *slog.Logger) telemetry.Config {
	generous := ratelimit.Limit{Count: 1_000_000, Per: time.Second}
	return telemetry.Config{
		Log:                     log,
		ClientErrorsUserLimit:   generous,
		ClientErrorsIPLimit:     generous,
		ClientErrorsServerLimit: generous,
	}
}
