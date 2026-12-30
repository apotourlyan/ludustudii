package env

import (
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/check"
)

// Names of the APP_ environment variables.
const (
	EnvAppPort               = "APP_PORT"
	EnvAppReadTimeout        = "APP_READ_TIMEOUT"
	EnvAppWriteTimeout       = "APP_WRITE_TIMEOUT" // #nosec G101 -- Environment variable name, not a credential.
	EnvAppOperationTimeout   = "APP_OPERATION_TIMEOUT"
	EnvAppIdleTimeout        = "APP_IDLE_TIMEOUT"
	EnvAppShutdownTimeout    = "APP_SHUTDOWN_TIMEOUT"
	EnvAppShutdownDrainDelay = "APP_SHUTDOWN_DRAIN_DELAY"
	EnvAppAPIDocs            = "APP_API_DOCS"
)

// Values Load uses for optional APP_ variables that are unset or empty.
const (
	DefaultAppReadTimeout  = 5 * time.Second
	DefaultAppWriteTimeout = 10 * time.Second
	// DefaultAppOperationTimeout is above DefaultDBStatementTimeout and below
	// DefaultAppWriteTimeout, as checkAcross requires.
	DefaultAppOperationTimeout   = 8 * time.Second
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
// rules that order DB_STATEMENT_TIMEOUT, APP_OPERATION_TIMEOUT and
// APP_WRITE_TIMEOUT.
type AppVars struct {
	AppPort               string
	AppReadTimeout        time.Duration
	AppWriteTimeout       time.Duration
	AppOperationTimeout   time.Duration
	AppIdleTimeout        time.Duration
	AppShutdownTimeout    time.Duration
	AppShutdownDrainDelay time.Duration
	AppAPIDocs            bool
}

// loadApp reads the APP_ variables and returns an error for each invalid or
// missing one.
func loadApp() (AppVars, []error) {
	var errs []error
	v := AppVars{
		AppPort: required(&errs, EnvAppPort, parsePort),
		AppReadTimeout: optional(&errs, EnvAppReadTimeout, DefaultAppReadTimeout,
			time.ParseDuration, check.Positive),
		AppWriteTimeout: optional(&errs, EnvAppWriteTimeout, DefaultAppWriteTimeout,
			time.ParseDuration, check.Positive),
		AppOperationTimeout: optional(&errs, EnvAppOperationTimeout, DefaultAppOperationTimeout,
			time.ParseDuration, check.Positive),
		AppIdleTimeout: optional(&errs, EnvAppIdleTimeout, DefaultAppIdleTimeout,
			time.ParseDuration, check.Positive),
		AppShutdownTimeout: optional(&errs, EnvAppShutdownTimeout, DefaultAppShutdownTimeout,
			time.ParseDuration, check.Positive),
		AppShutdownDrainDelay: optional(&errs, EnvAppShutdownDrainDelay, DefaultAppShutdownDrainDelay,
			time.ParseDuration, check.ZeroOrMore),
		AppAPIDocs: optional(&errs, EnvAppAPIDocs, DefaultAppAPIDocs, strconv.ParseBool),
	}
	return v, errs
}

// parsePort reads a decimal port, and writes it in its shortest form.
func parsePort(text string) (string, error) {
	port, err := strconv.ParseUint(text, 10, 16)
	if err != nil || port == 0 {
		return "", errors.New("must be a decimal port between 1 and 65535")
	}
	return strconv.FormatUint(port, 10), nil
}

// logAttrs returns the APP_ values as log attrs.
//
//nolint:sloglint // Preserve the exact environment variable names as log keys.
func (v *AppVars) logAttrs() []slog.Attr {
	return []slog.Attr{
		slog.String(EnvAppPort, v.AppPort),
		slog.Duration(EnvAppReadTimeout, v.AppReadTimeout),
		slog.Duration(EnvAppWriteTimeout, v.AppWriteTimeout),
		slog.Duration(EnvAppOperationTimeout, v.AppOperationTimeout),
		slog.Duration(EnvAppIdleTimeout, v.AppIdleTimeout),
		slog.Duration(EnvAppShutdownTimeout, v.AppShutdownTimeout),
		slog.Duration(EnvAppShutdownDrainDelay, v.AppShutdownDrainDelay),
		slog.Bool(EnvAppAPIDocs, v.AppAPIDocs),
	}
}
