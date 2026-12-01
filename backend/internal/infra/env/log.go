package env

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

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

// loadLog reads the LOG_ variables and reports every invalid one, joined into
// one error.
func loadLog() (LogVars, error) {
	var v LogVars
	var errs []error
	var err error

	v.LogLevel, err = getEnvLevel(EnvLogLevel, DefaultLogLevel)
	errs = append(errs, err)

	v.LogFormat, err = getEnvFormat(EnvLogFormat, DefaultLogFormat)
	errs = append(errs, err)

	return v, errors.Join(errs...)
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

func getEnvLevel(key string, defaultValue slog.Level) (*slog.LevelVar, error) {
	var value slog.LevelVar
	valueStr := os.Getenv(key)
	if valueStr == "" {
		value.Set(defaultValue)
		return &value, nil
	}
	if err := value.UnmarshalText([]byte(valueStr)); err != nil {
		return nil, fmt.Errorf("parse env %s: %w", key, err)
	}
	return &value, nil
}

func getEnvFormat(key string, defaultValue logging.Format) (logging.Format, error) {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue, nil
	}
	var value logging.Format
	if err := value.UnmarshalText([]byte(valueStr)); err != nil {
		return 0, fmt.Errorf("parse env %s: %w", key, err)
	}
	return value, nil
}
