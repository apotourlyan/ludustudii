package env

import (
	"errors"
	"log/slog"
)

// Names of the EVENTS_ environment variables.
const (
	EnvEventsStreamLimit        = "EVENTS_STREAM_LIMIT"
	EnvEventsStreamLimitPerUser = "EVENTS_STREAM_LIMIT_PER_USER"
)

// Values Load uses for EVENTS_ variables that are unset or empty.
const (
	// The server may have 2000 event streams open at once (ADR 0065), a
	// capacity limit: each holds a connection, so the process's
	// file-descriptor limit must allow them.
	DefaultEventsStreamLimit = 2000
	// A user may have 8 event streams open at once (ADR 0065): a browser
	// holds one, however many tabs it has open, so 8 serve several
	// browsers and devices.
	DefaultEventsStreamLimitPerUser = 8
)

// EventsVars holds the EVENTS_ variables, which are optional. The server
// may have EVENTS_STREAM_LIMIT event streams open at once, and a user
// EVENTS_STREAM_LIMIT_PER_USER (ADR 0065); both are decimal integers, and
// Load doesn't check that they are positive.
type EventsVars struct {
	EventsStreamLimit        int
	EventsStreamLimitPerUser int
}

// loadEvents reads the EVENTS_ variables and reports every invalid one,
// joined into one error.
func loadEvents() (EventsVars, error) {
	var v EventsVars
	var errs []error
	var err error

	v.EventsStreamLimit, err = getEnvInt(EnvEventsStreamLimit, DefaultEventsStreamLimit)
	errs = append(errs, err)

	v.EventsStreamLimitPerUser, err = getEnvInt(
		EnvEventsStreamLimitPerUser, DefaultEventsStreamLimitPerUser)
	errs = append(errs, err)

	return v, errors.Join(errs...)
}

// logAttrs returns the EVENTS_ values as log attrs.
//
//nolint:sloglint // Preserve the exact environment variable names as log keys.
func (v *EventsVars) logAttrs() []slog.Attr {
	return []slog.Attr{
		slog.Int(EnvEventsStreamLimit, v.EventsStreamLimit),
		slog.Int(EnvEventsStreamLimitPerUser, v.EventsStreamLimitPerUser),
	}
}
