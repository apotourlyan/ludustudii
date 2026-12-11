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
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/ratelimit"
	"github.com/apotourlyan/ludustudii/internal/services/identity"
	"github.com/apotourlyan/ludustudii/internal/services/lcards"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry"
	"github.com/apotourlyan/ludustudii/internal/testkit/identitytest"
)

// Services are services a test builds itself, from a configuration of its
// own, such as one with a low limit. NewWith builds those left nil as New
// does.
type Services struct {
	Identity  *identity.Service
	Telemetry *telemetry.Service
}

// New returns the API surface with every service built on db, the identity
// service as identitytest.New builds it and the telemetry service from
// TelemetryConfig, discarding its reports, reporting handler errors to
// onError. It fails the test if a service can't be built.
func New(t *testing.T, db *sql.DB, onError httpkit.ErrorHandler) *api.Surface {
	t.Helper()
	return NewWith(t, db, onError, Services{})
}

// NewWith returns the API surface with the services of s, and every other
// service built on db as New builds it, reporting handler errors to onError.
func NewWith(t *testing.T, db *sql.DB, onError httpkit.ErrorHandler, s Services) *api.Surface {
	t.Helper()
	if s.Identity == nil {
		s.Identity = identitytest.New(t, db)
	}
	if s.Telemetry == nil {
		s.Telemetry = Telemetry(t, slog.New(slog.DiscardHandler))
	}
	return api.New(s.Identity, lcards.New(db), s.Telemetry, onError)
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
