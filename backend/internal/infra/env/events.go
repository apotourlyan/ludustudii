package env

import (
	"log/slog"
)

// Names of the EVENTS_ environment variables.
const (
	EnvEventsStreamLimitPerUser = "EVENTS_STREAM_LIMIT_PER_USER"
)

// Values Load uses for EVENTS_ variables that are unset or empty.
const (
	// A user may have 8 event streams open at once (ADR 0065): a browser
	// holds one, however many tabs it has open, so 8 serve several
	// browsers and devices.
	DefaultEventsStreamLimitPerUser = 8
)

// EventsVars holds the EVENTS_ variables, which are optional. A user may
// have EVENTS_STREAM_LIMIT_PER_USER event streams open at once (ADR 0065);
// it's a decimal integer, and Load doesn't check that it's positive.
type EventsVars struct {
	EventsStreamLimitPerUser int
}

// loadEvents reads the EVENTS_ variables and reports every invalid one.
func loadEvents() (EventsVars, error) {
	var v EventsVars
	var err error
	v.EventsStreamLimitPerUser, err = getEnvInt(
		EnvEventsStreamLimitPerUser, DefaultEventsStreamLimitPerUser)
	return v, err
}

// logAttrs returns the EVENTS_ values as log attrs.
//
//nolint:sloglint // Preserve the exact environment variable names as log keys.
func (v *EventsVars) logAttrs() []slog.Attr {
	return []slog.Attr{
		slog.Int(EnvEventsStreamLimitPerUser, v.EventsStreamLimitPerUser),
	}
}
