package env

import (
	"log/slog"
	"strconv"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/check"
)

// Names of the TELEMETRY_ environment variables.
const (
	EnvTelemetryClientErrorsUserLimitCount    = "TELEMETRY_CLIENT_ERRORS_USER_LIMIT_COUNT"
	EnvTelemetryClientErrorsUserLimitPeriod   = "TELEMETRY_CLIENT_ERRORS_USER_LIMIT_PERIOD"
	EnvTelemetryClientErrorsIPLimitCount      = "TELEMETRY_CLIENT_ERRORS_IP_LIMIT_COUNT"
	EnvTelemetryClientErrorsIPLimitPeriod     = "TELEMETRY_CLIENT_ERRORS_IP_LIMIT_PERIOD"
	EnvTelemetryClientErrorsServerLimitCount  = "TELEMETRY_CLIENT_ERRORS_SERVER_LIMIT_COUNT"
	EnvTelemetryClientErrorsServerLimitPeriod = "TELEMETRY_CLIENT_ERRORS_SERVER_LIMIT_PERIOD"
)

// Values Load uses for TELEMETRY_ variables that are unset or empty.
const (
	// A user, or a client IP without a session, may send 10 requests of
	// client error reports a minute, and the whole server takes 300 (ADR
	// 0057).
	DefaultTelemetryClientErrorsUserLimitCount    = 10
	DefaultTelemetryClientErrorsUserLimitPeriod   = time.Minute
	DefaultTelemetryClientErrorsIPLimitCount      = 10
	DefaultTelemetryClientErrorsIPLimitPeriod     = time.Minute
	DefaultTelemetryClientErrorsServerLimitCount  = 300
	DefaultTelemetryClientErrorsServerLimitPeriod = time.Minute
)

// TelemetryVars holds the TELEMETRY_ variables, which are optional.
// TELEMETRY_CLIENT_ERRORS_USER_LIMIT_COUNT requests of client error reports
// are allowed per user every TELEMETRY_CLIENT_ERRORS_USER_LIMIT_PERIOD,
// TELEMETRY_CLIENT_ERRORS_IP_LIMIT_COUNT per client IP, for requests
// without a session, every TELEMETRY_CLIENT_ERRORS_IP_LIMIT_PERIOD, and
// TELEMETRY_CLIENT_ERRORS_SERVER_LIMIT_COUNT for the whole server every
// TELEMETRY_CLIENT_ERRORS_SERVER_LIMIT_PERIOD (ADR 0057); the counts are
// decimal integers of at least 1, and the periods use time.ParseDuration
// syntax and must be positive.
type TelemetryVars struct {
	TelemetryClientErrorsUserLimitCount    int
	TelemetryClientErrorsUserLimitPeriod   time.Duration
	TelemetryClientErrorsIPLimitCount      int
	TelemetryClientErrorsIPLimitPeriod     time.Duration
	TelemetryClientErrorsServerLimitCount  int
	TelemetryClientErrorsServerLimitPeriod time.Duration
}

// loadTelemetry reads the TELEMETRY_ variables and returns an error for each
// invalid one.
func loadTelemetry() (TelemetryVars, []error) {
	var errs []error
	v := TelemetryVars{
		TelemetryClientErrorsUserLimitCount: optional(&errs,
			EnvTelemetryClientErrorsUserLimitCount, DefaultTelemetryClientErrorsUserLimitCount,
			strconv.Atoi, check.AtLeast(1)),
		TelemetryClientErrorsUserLimitPeriod: optional(&errs,
			EnvTelemetryClientErrorsUserLimitPeriod, DefaultTelemetryClientErrorsUserLimitPeriod,
			time.ParseDuration, check.Positive),
		TelemetryClientErrorsIPLimitCount: optional(&errs,
			EnvTelemetryClientErrorsIPLimitCount, DefaultTelemetryClientErrorsIPLimitCount,
			strconv.Atoi, check.AtLeast(1)),
		TelemetryClientErrorsIPLimitPeriod: optional(&errs,
			EnvTelemetryClientErrorsIPLimitPeriod, DefaultTelemetryClientErrorsIPLimitPeriod,
			time.ParseDuration, check.Positive),
		TelemetryClientErrorsServerLimitCount: optional(&errs,
			EnvTelemetryClientErrorsServerLimitCount, DefaultTelemetryClientErrorsServerLimitCount,
			strconv.Atoi, check.AtLeast(1)),
		TelemetryClientErrorsServerLimitPeriod: optional(&errs,
			EnvTelemetryClientErrorsServerLimitPeriod, DefaultTelemetryClientErrorsServerLimitPeriod,
			time.ParseDuration, check.Positive),
	}
	return v, errs
}

// logAttrs returns the TELEMETRY_ values as log attrs.
//
//nolint:sloglint // Preserve the exact environment variable names as log keys.
func (v *TelemetryVars) logAttrs() []slog.Attr {
	return []slog.Attr{
		slog.Int(EnvTelemetryClientErrorsUserLimitCount, v.TelemetryClientErrorsUserLimitCount),
		slog.Duration(EnvTelemetryClientErrorsUserLimitPeriod, v.TelemetryClientErrorsUserLimitPeriod),
		slog.Int(EnvTelemetryClientErrorsIPLimitCount, v.TelemetryClientErrorsIPLimitCount),
		slog.Duration(EnvTelemetryClientErrorsIPLimitPeriod, v.TelemetryClientErrorsIPLimitPeriod),
		slog.Int(EnvTelemetryClientErrorsServerLimitCount, v.TelemetryClientErrorsServerLimitCount),
		slog.Duration(EnvTelemetryClientErrorsServerLimitPeriod, v.TelemetryClientErrorsServerLimitPeriod),
	}
}
