// Package env loads the server configuration from environment variables.
//
// Each variable area has its own file holding the variable names, defaults,
// parsing and log attrs of that area: db.go (DB_), app.go (APP_), log.go
// (LOG_), auth.go (AUTH_), telemetry.go (TELEMETRY_) and events.go
// (EVENTS_). parse.go holds what reads one variable and the error it reports
// for it, and load.go the rules across variables. The range checks come from
// kit/check.
package env

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/apotourlyan/ludustudii/internal/kit/password"
)

// Vars holds the configuration read by Load, one embedded struct per variable
// area. Field names mirror the Env constants.
type Vars struct {
	DBVars
	AppVars
	LogVars
	AuthVars
	TelemetryVars
	EventsVars
}

// Load reads every variable area from the environment. Each area's Vars type
// describes its variables and how they are parsed; optional variables that
// are unset or empty fall back to the Default constants. It then checks the
// rules across variables (checkAcross). Load reports every invalid or
// missing variable, from all areas, and every rule broken, joined into one
// error.
func Load() (*Vars, error) {
	db, errsDB := loadDB()
	app, errsApp := loadApp()
	log, errsLog := loadLog()
	auth, errsAuth := loadAuth()
	telemetry, errsTelemetry := loadTelemetry()
	events, errsEvents := loadEvents()
	v := &Vars{
		DBVars: db, AppVars: app, LogVars: log, AuthVars: auth,
		TelemetryVars: telemetry, EventsVars: events,
	}
	errs := slices.Concat(errsDB, errsApp, errsLog, errsAuth, errsTelemetry, errsEvents)
	errs = append(errs, checkAcross(v, failedVars(errs))...)
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return v, nil
}

// failedVars returns the names of the variables errs reports a problem of
// their own for.
func failedVars(errs []error) map[string]bool {
	failed := map[string]bool{}
	for _, err := range errs {
		if ve, ok := errors.AsType[*varError](err); ok {
			failed[ve.name] = true
		}
	}
	return failed
}

// checkAcross returns an error for each rule across variables that v breaks.
// A rule is checked only when each of its variables passed on its own, that
// is, when failed names none of them, so a variable's own problem isn't also
// reported as a broken rule.
//
// DB_MAX_IDLE_CONNS must be at most DB_MAX_OPEN_CONNS: database/sql would
// silently lower it to that.
//
// DB_STATEMENT_TIMEOUT, when not 0, must be below APP_OPERATION_TIMEOUT, so
// that a database that still answers cancels a statement, and says so,
// before the server stops waiting for it. APP_OPERATION_TIMEOUT must be below
// APP_WRITE_TIMEOUT, so that a request that ran out of time can still write
// its 500 before the write deadline (ADR 0077).
//
// AUTH_ARGON2_MEMORY must be at least password.MinMemory KiB for each of the
// AUTH_ARGON2_PARALLELISM lanes.
func checkAcross(v *Vars, failed map[string]bool) []error {
	var errs []error
	if !failed[EnvDBMaxIdleConns] && !failed[EnvDBMaxOpenConns] &&
		v.DBMaxIdleConns > v.DBMaxOpenConns {
		errs = append(errs, fmt.Errorf("check env %s and %s: %s must be at most %s, got %d and %d",
			EnvDBMaxIdleConns, EnvDBMaxOpenConns, EnvDBMaxIdleConns, EnvDBMaxOpenConns,
			v.DBMaxIdleConns, v.DBMaxOpenConns))
	}
	if !failed[EnvDBStatementTimeout] && !failed[EnvAppOperationTimeout] &&
		v.DBStatementTimeout > 0 && v.DBStatementTimeout >= v.AppOperationTimeout {
		errs = append(errs, fmt.Errorf("check env %s and %s: %s must be below %s, got %s and %s",
			EnvDBStatementTimeout, EnvAppOperationTimeout, EnvDBStatementTimeout, EnvAppOperationTimeout,
			v.DBStatementTimeout, v.AppOperationTimeout))
	}
	if !failed[EnvAppOperationTimeout] && !failed[EnvAppWriteTimeout] &&
		v.AppOperationTimeout >= v.AppWriteTimeout {
		errs = append(errs, fmt.Errorf("check env %s and %s: %s must be below %s, got %s and %s",
			EnvAppOperationTimeout, EnvAppWriteTimeout, EnvAppOperationTimeout, EnvAppWriteTimeout,
			v.AppOperationTimeout, v.AppWriteTimeout))
	}
	if !failed[EnvAuthArgon2Memory] && !failed[EnvAuthArgon2Parallelism] &&
		v.AuthArgon2Memory < password.MinMemory*uint32(v.AuthArgon2Parallelism) {
		errs = append(errs, fmt.Errorf("check env %s and %s: %s must be at least %d for each of %s, got %d and %d",
			EnvAuthArgon2Memory, EnvAuthArgon2Parallelism, EnvAuthArgon2Memory,
			password.MinMemory, EnvAuthArgon2Parallelism,
			v.AuthArgon2Memory, v.AuthArgon2Parallelism))
	}
	return errs
}

// LogAttrs returns the loaded values as log attrs keyed by environment
// variable name, with secrets redacted.
func (v *Vars) LogAttrs() []slog.Attr {
	return slices.Concat(
		v.DBVars.logAttrs(), v.AppVars.logAttrs(), v.LogVars.logAttrs(),
		v.AuthVars.logAttrs(), v.TelemetryVars.logAttrs(),
		v.EventsVars.logAttrs(),
	)
}
