// Package env loads the server configuration from environment variables.
//
// Each variable area has its own file holding the variable names, defaults,
// parsing and log attrs of that area: db.go (DB_), app.go (APP_), log.go
// (LOG_), auth.go (AUTH_), telemetry.go (TELEMETRY_) and events.go
// (EVENTS_). parse.go holds the parsers several areas share.
package env

import (
	"errors"
	"log/slog"
	"slices"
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
// are unset or empty fall back to the Default constants. Load reports every
// invalid or missing variable, from all areas, joined into one error.
func Load() (*Vars, error) {
	db, errDB := loadDB()
	app, errApp := loadApp()
	log, errLog := loadLog()
	auth, errAuth := loadAuth()
	telemetry, errTelemetry := loadTelemetry()
	events, errEvents := loadEvents()
	if err := errors.Join(errDB, errApp, errLog, errAuth, errTelemetry, errEvents); err != nil {
		return nil, err
	}
	return &Vars{
		DBVars: db, AppVars: app, LogVars: log, AuthVars: auth,
		TelemetryVars: telemetry, EventsVars: events,
	}, nil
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
