package env

import (
	"log/slog"

	"github.com/apotourlyan/ludustudii/internal/infra/logging"
)

// Names of the LOG_ environment variables.
const (
	EnvLogLevel  = "LOG_LEVEL"
	EnvLogFormat = "LOG_FORMAT"
)

// Values Load uses for optional LOG_ variables that are unset or empty.
const (
	DefaultLogLevel  = slog.LevelInfo
	DefaultLogFormat = logging.FormatJSON
)

// LogVars holds the LOG_ variables, which are optional. LOG_LEVEL uses
// slog.Level names (such as "debug" or "warn") and LOG_FORMAT is "json" or
// "text".
type LogVars struct {
	LogLevel  *slog.LevelVar
	LogFormat logging.Format
}

// loadLog reads the LOG_ variables and returns an error for each invalid
// one.
func loadLog() (LogVars, []error) {
	var errs []error
	v := LogVars{
		LogLevel:  optional(&errs, EnvLogLevel, newLevelVar(DefaultLogLevel), parseLevel),
		LogFormat: optional(&errs, EnvLogFormat, DefaultLogFormat, parseFormat),
	}
	return v, errs
}

// logAttrs returns the LOG_ values as log attrs.
//
//nolint:sloglint // Preserve the exact environment variable names as log keys.
func (v *LogVars) logAttrs() []slog.Attr {
	return []slog.Attr{
		slog.String(EnvLogLevel, v.LogLevel.Level().String()),
		slog.String(EnvLogFormat, v.LogFormat.String()),
	}
}

// newLevelVar returns a level variable set to level.
func newLevelVar(level slog.Level) *slog.LevelVar {
	var v slog.LevelVar
	v.Set(level)
	return &v
}

func parseLevel(text string) (*slog.LevelVar, error) {
	var level slog.Level
	err := level.UnmarshalText([]byte(text))
	return newLevelVar(level), err
}

func parseFormat(text string) (logging.Format, error) {
	var format logging.Format
	err := format.UnmarshalText([]byte(text))
	return format, err
}
