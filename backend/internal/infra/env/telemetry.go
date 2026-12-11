package env

import (
	"errors"
	"log/slog"
	"time"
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
// decimal integers and the periods use time.ParseDuration syntax, and Load
// doesn't check that they are positive.
type TelemetryVars struct {
	TelemetryClientErrorsUserLimitCount    int
	TelemetryClientErrorsUserLimitPeriod   time.Duration
	TelemetryClientErrorsIPLimitCount      int
	TelemetryClientErrorsIPLimitPeriod     time.Duration
	TelemetryClientErrorsServerLimitCount  int
	TelemetryClientErrorsServerLimitPeriod time.Duration
}

// loadTelemetry reads the TELEMETRY_ variables and reports every invalid
// one, joined into one error.
func loadTelemetry() (TelemetryVars, error) {
	var v TelemetryVars
	var errs []error
	var err error

	v.TelemetryClientErrorsUserLimitCount, err = getEnvInt(
		EnvTelemetryClientErrorsUserLimitCount, DefaultTelemetryClientErrorsUserLimitCount)
	errs = append(errs, err)

	v.TelemetryClientErrorsUserLimitPeriod, err = getEnvDuration(
		EnvTelemetryClientErrorsUserLimitPeriod, DefaultTelemetryClientErrorsUserLimitPeriod)
	errs = append(errs, err)

	v.TelemetryClientErrorsIPLimitCount, err = getEnvInt(
		EnvTelemetryClientErrorsIPLimitCount, DefaultTelemetryClientErrorsIPLimitCount)
	errs = append(errs, err)

	v.TelemetryClientErrorsIPLimitPeriod, err = getEnvDuration(
		EnvTelemetryClientErrorsIPLimitPeriod, DefaultTelemetryClientErrorsIPLimitPeriod)
	errs = append(errs, err)

	v.TelemetryClientErrorsServerLimitCount, err = getEnvInt(
		EnvTelemetryClientErrorsServerLimitCount, DefaultTelemetryClientErrorsServerLimitCount)
	errs = append(errs, err)

	v.TelemetryClientErrorsServerLimitPeriod, err = getEnvDuration(
		EnvTelemetryClientErrorsServerLimitPeriod, DefaultTelemetryClientErrorsServerLimitPeriod)
	errs = append(errs, err)

	return v, errors.Join(errs...)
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
