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

// variable is an environment variable's name and the value loaded for it.
type variable struct {
	name string
	val  any
}

// rule is a rule across two variables.
type rule struct {
	holds  bool // Whether the values keep the rule.
	first  variable
	must   string // What first must be to second, such as "must be below".
	second variable
}

// err returns the error that reports r as broken.
func (r rule) err() error {
	return fmt.Errorf("check env %s and %s: %s %s %s, got %v and %v",
		r.first.name, r.second.name, r.first.name, r.must, r.second.name,
		r.first.val, r.second.val)
}

// checkAcross returns an error for each rule across variables that v breaks.
// A rule is checked only when each of its variables passed on its own, that
// is, when failed names neither of them, so a variable's own problem isn't
// also reported as a broken rule.
func checkAcross(v *Vars, failed map[string]bool) []error {
	rules := []rule{
		{
			// database/sql would silently lower the idle connections to the
			// open ones.
			holds:  v.DBMaxIdleConns <= v.DBMaxOpenConns,
			first:  variable{EnvDBMaxIdleConns, v.DBMaxIdleConns},
			must:   "must be at most",
			second: variable{EnvDBMaxOpenConns, v.DBMaxOpenConns},
		},
		{
			// A database that still answers cancels a statement, and says so,
			// before the server stops waiting for it (ADR 0077). A statement
			// timeout of 0, which sets none, always keeps the rule.
			holds:  v.DBStatementTimeout < v.AppOperationTimeout,
			first:  variable{EnvDBStatementTimeout, v.DBStatementTimeout},
			must:   "must be below",
			second: variable{EnvAppOperationTimeout, v.AppOperationTimeout},
		},
		{
			// A request that ran out of time can still write its 500 before
			// the write deadline (ADR 0077).
			holds:  v.AppOperationTimeout < v.AppWriteTimeout,
			first:  variable{EnvAppOperationTimeout, v.AppOperationTimeout},
			must:   "must be below",
			second: variable{EnvAppWriteTimeout, v.AppWriteTimeout},
		},
		{
			// Argon2 needs password.MinMemory KiB for each of its lanes.
			holds:  v.AuthArgon2Memory >= password.MinMemory*uint32(v.AuthArgon2Parallelism),
			first:  variable{EnvAuthArgon2Memory, v.AuthArgon2Memory},
			must:   fmt.Sprintf("must be at least %d for each of", password.MinMemory),
			second: variable{EnvAuthArgon2Parallelism, v.AuthArgon2Parallelism},
		},
	}
	var errs []error
	for _, r := range rules {
		if failed[r.first.name] || failed[r.second.name] || r.holds {
			continue
		}
		errs = append(errs, r.err())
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
