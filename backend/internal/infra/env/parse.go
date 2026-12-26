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

// optional returns the value of the optional variable name: its text as
// parse reads it, or defaultValue when it is unset or empty. The checks
// run in order, on the default too, up to the first that fails. A value that
// doesn't parse or fails a check adds one varError to errs, and optional
// returns the zero value.
func optional[T any](
	errs *[]error, name string, defaultValue T,
	parse func(string) (T, error), checks ...func(T) error,
) T {
	text := os.Getenv(name)
	if text == "" {
		return checked(errs, name, defaultValue, checks)
	}
	return parsed(errs, name, text, parse, checks)
}

// required returns the value of the required variable name: its text as
// parse reads it. The checks run in order, up to the first that fails. A
// variable that is unset or empty, doesn't parse or fails a check adds one
// varError to errs, and required returns the zero value.
func required[T any](
	errs *[]error, name string,
	parse func(string) (T, error), checks ...func(T) error,
) T {
	text := os.Getenv(name)
	if text == "" {
		*errs = append(*errs, notSetError(name))
		return *new(T)
	}
	return parsed(errs, name, text, parse, checks)
}

// parsed returns the value parse reads from text, the variable name's, once
// it has passed the checks. If it fails, parsed adds the error to errs and
// returns the zero value.
func parsed[T any](
	errs *[]error, name, text string,
	parse func(string) (T, error), checks []func(T) error,
) T {
	val, err := parse(text)
	if err != nil {
		*errs = append(*errs, invalidError(name, err))
		return *new(T)
	}
	return checked(errs, name, val, checks)
}

// checked returns val, the variable name's value, once it has passed the
// checks. If it fails one, checked adds the error to errs and returns the
// zero value.
func checked[T any](errs *[]error, name string, val T, checks []func(T) error) T {
	for _, check := range checks {
		if err := check(val); err != nil {
			*errs = append(*errs, invalidError(name, err))
			return *new(T)
		}
	}
	return val
}

// The parsers below read a variable's text, for a type the standard library
// has no func(string) (T, error) for.

// parseString reads any text as it is.
func parseString(text string) (string, error) { return text, nil }

func parseUint32(text string) (uint32, error) {
	val, err := strconv.ParseUint(text, 10, 32)
	return uint32(val), err // #nosec G115 -- Parsed with a 32-bit limit.
}

func parseUint8(text string) (uint8, error) {
	val, err := strconv.ParseUint(text, 10, 8)
	return uint8(val), err // #nosec G115 -- Parsed with an 8-bit limit.
}

// The getEnv helpers below read one variable each. An optional variable
// that is unset or empty yields its default; an invalid value yields a
// varError.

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
