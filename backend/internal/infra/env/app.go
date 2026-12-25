package env

import (
	"fmt"
	"log/slog"
	"time"
)

// Names of the APP_ environment variables.
const (
	EnvAppPort               = "APP_PORT"
	EnvAppReadTimeout        = "APP_READ_TIMEOUT"
	EnvAppWriteTimeout       = "APP_WRITE_TIMEOUT" // #nosec G101 -- Environment variable name, not a credential.
	EnvAppIdleTimeout        = "APP_IDLE_TIMEOUT"
	EnvAppShutdownTimeout    = "APP_SHUTDOWN_TIMEOUT"
	EnvAppShutdownDrainDelay = "APP_SHUTDOWN_DRAIN_DELAY"
	EnvAppAPIDocs            = "APP_API_DOCS"
)

// Values Load uses for optional APP_ variables that are unset or empty.
const (
	DefaultAppReadTimeout        = 5 * time.Second
	DefaultAppWriteTimeout       = 10 * time.Second
	DefaultAppIdleTimeout        = 90 * time.Second
	DefaultAppShutdownTimeout    = 15 * time.Second
	DefaultAppShutdownDrainDelay = 0 * time.Second
	DefaultAppAPIDocs            = false
)

// AppVars holds the APP_ variables. APP_PORT is required and must be a
// decimal port from 1 to 65535. The others are optional: the timeouts and
// the drain delay use time.ParseDuration syntax, the timeouts must be
// positive and the drain delay 0 or more, and APP_API_DOCS uses
// strconv.ParseBool syntax (such as "true" or "0"). checkAcross holds the
// rule between APP_WRITE_TIMEOUT and DB_STATEMENT_TIMEOUT.
type AppVars struct {
	AppPort               string
	AppReadTimeout        time.Duration
	AppWriteTimeout       time.Duration
	AppIdleTimeout        time.Duration
	AppShutdownTimeout    time.Duration
	AppShutdownDrainDelay time.Duration
	AppAPIDocs            bool
}

// loadApp reads the APP_ variables and returns an error for each invalid or
// missing one.
func loadApp() (AppVars, []error) {
	var v AppVars
	var errs []error
	var err error

	v.AppPort, err = getEnvPort(EnvAppPort)
	errs = append(errs, err)

	v.AppReadTimeout, err = getEnvPositiveDuration(EnvAppReadTimeout, DefaultAppReadTimeout)
	errs = append(errs, err)

	v.AppWriteTimeout, err = getEnvPositiveDuration(EnvAppWriteTimeout, DefaultAppWriteTimeout)
	errs = append(errs, err)

	v.AppIdleTimeout, err = getEnvPositiveDuration(EnvAppIdleTimeout, DefaultAppIdleTimeout)
	errs = append(errs, err)

	v.AppShutdownTimeout, err = getEnvPositiveDuration(EnvAppShutdownTimeout, DefaultAppShutdownTimeout)
	errs = append(errs, err)

	v.AppShutdownDrainDelay, err = getEnvDuration(EnvAppShutdownDrainDelay, DefaultAppShutdownDrainDelay)
	if err == nil && v.AppShutdownDrainDelay < 0 {
		err = invalidError(EnvAppShutdownDrainDelay,
			fmt.Errorf("must be 0 or more, got %v", v.AppShutdownDrainDelay))
	}
	errs = append(errs, err)

	v.AppAPIDocs, err = getEnvBool(EnvAppAPIDocs, DefaultAppAPIDocs)
	errs = append(errs, err)

	return v, errs
}

// logAttrs returns the APP_ values as log attrs.
//
//nolint:sloglint // Preserve the exact environment variable names as log keys.
func (v *AppVars) logAttrs() []slog.Attr {
	return []slog.Attr{
		slog.String(EnvAppPort, v.AppPort),
		slog.Duration(EnvAppReadTimeout, v.AppReadTimeout),
		slog.Duration(EnvAppWriteTimeout, v.AppWriteTimeout),
		slog.Duration(EnvAppIdleTimeout, v.AppIdleTimeout),
		slog.Duration(EnvAppShutdownTimeout, v.AppShutdownTimeout),
		slog.Duration(EnvAppShutdownDrainDelay, v.AppShutdownDrainDelay),
		slog.Bool(EnvAppAPIDocs, v.AppAPIDocs),
	}
}
