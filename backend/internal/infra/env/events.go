package env

import (
	"log/slog"
	"strconv"

	"github.com/apotourlyan/ludustudii/internal/kit/check"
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
// EVENTS_STREAM_LIMIT_PER_USER (ADR 0065); both are decimal integers of
// at least 1.
type EventsVars struct {
	EventsStreamLimit        int
	EventsStreamLimitPerUser int
}

// loadEvents reads the EVENTS_ variables and returns an error for each
// invalid one.
func loadEvents() (EventsVars, []error) {
	var errs []error
	v := EventsVars{
		EventsStreamLimit: optional(&errs, EnvEventsStreamLimit, DefaultEventsStreamLimit,
			strconv.Atoi, check.AtLeast(1)),
		EventsStreamLimitPerUser: optional(&errs, EnvEventsStreamLimitPerUser, DefaultEventsStreamLimitPerUser,
			strconv.Atoi, check.AtLeast(1)),
	}
	return v, errs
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
