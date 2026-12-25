package env

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

// varError is a problem of one variable on its own: a required one isn't
// set, or a value doesn't parse or is out of range. It carries the
// variable's name, so that Load checks no rule across variables (see
// checkAcross) for a variable that already failed.
type varError struct {
	name string
	err  error
}

func (e *varError) Error() string { return e.err.Error() }

func (e *varError) Unwrap() error { return e.err }

// notSetError reports the required variable name as not set.
func notSetError(name string) error {
	return &varError{name: name, err: fmt.Errorf("get env %s: not set", name)}
}

// invalidError reports the value of the variable name as invalid, for the
// reason err.
func invalidError(name string, err error) error {
	return &varError{name: name, err: fmt.Errorf("parse env %s: %w", name, err)}
}

// The parsers below read one variable each. An optional variable that is
// unset or empty yields its default; an invalid value yields a varError.

func getEnvPort(key string) (string, error) {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return "", notSetError(key)
	}
	port, err := strconv.ParseUint(valueStr, 10, 16)
	if err != nil || port == 0 {
		return "", invalidError(key, errors.New("must be a decimal port between 1 and 65535"))
	}
	return strconv.FormatUint(port, 10), nil
}

func getEnvInt(key string, defaultValue int) (int, error) {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue, nil
	}
	value, err := strconv.Atoi(valueStr)
	if err != nil {
		return 0, invalidError(key, err)
	}
	return value, nil
}

// getEnvPositiveInt is getEnvInt for a variable that must be at least 1.
func getEnvPositiveInt(key string, defaultValue int) (int, error) {
	value, err := getEnvInt(key, defaultValue)
	if err != nil {
		return 0, err
	}
	if value < 1 {
		return 0, invalidError(key, fmt.Errorf("must be at least 1, got %d", value))
	}
	return value, nil
}

func getEnvUint32(key string, defaultValue uint32) (uint32, error) {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue, nil
	}
	value, err := strconv.ParseUint(valueStr, 10, 32)
	if err != nil {
		return 0, invalidError(key, err)
	}
	return uint32(value), nil // #nosec G115 -- Parsed with a 32-bit limit.
}

// getEnvUint32Range is getEnvUint32 for a variable that must be from lowest
// to highest.
func getEnvUint32Range(key string, defaultValue, lowest, highest uint32) (uint32, error) {
	value, err := getEnvUint32(key, defaultValue)
	if err != nil {
		return 0, err
	}
	if value < lowest || value > highest {
		return 0, invalidError(key, fmt.Errorf("must be %d to %d, got %d", lowest, highest, value))
	}
	return value, nil
}

func getEnvUint8(key string, defaultValue uint8) (uint8, error) {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue, nil
	}
	value, err := strconv.ParseUint(valueStr, 10, 8)
	if err != nil {
		return 0, invalidError(key, err)
	}
	return uint8(value), nil // #nosec G115 -- Parsed with an 8-bit limit.
}

func getEnvDuration(key string, defaultValue time.Duration) (time.Duration, error) {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue, nil
	}
	value, err := time.ParseDuration(valueStr)
	if err != nil {
		return 0, invalidError(key, err)
	}
	return value, nil
}

// getEnvPositiveDuration is getEnvDuration for a variable that must be
// positive.
func getEnvPositiveDuration(key string, defaultValue time.Duration) (time.Duration, error) {
	value, err := getEnvDuration(key, defaultValue)
	if err != nil {
		return 0, err
	}
	if value <= 0 {
		return 0, invalidError(key, fmt.Errorf("must be positive, got %v", value))
	}
	return value, nil
}

func getEnvBool(key string, defaultValue bool) (bool, error) {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue, nil
	}
	value, err := strconv.ParseBool(valueStr)
	if err != nil {
		return false, invalidError(key, err)
	}
	return value, nil
}
