package env

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// The parsers below read one variable each. An optional variable that is
// unset or empty yields its default; an invalid value yields an error that
// names the variable.

func getEnvPort(key string) (string, error) {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return "", fmt.Errorf("get env %s: not set", key)
	}
	port, err := strconv.ParseUint(valueStr, 10, 16)
	if err != nil || port == 0 {
		return "", fmt.Errorf("parse env %s: must be a decimal port between 1 and 65535", key)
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
		return 0, fmt.Errorf("parse env %s: %w", key, err)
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
		return 0, fmt.Errorf("parse env %s: %w", key, err)
	}
	return uint32(value), nil // #nosec G115 -- Parsed with a 32-bit limit.
}

func getEnvUint8(key string, defaultValue uint8) (uint8, error) {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue, nil
	}
	value, err := strconv.ParseUint(valueStr, 10, 8)
	if err != nil {
		return 0, fmt.Errorf("parse env %s: %w", key, err)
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
		return 0, fmt.Errorf("parse env %s: %w", key, err)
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
		return false, fmt.Errorf("parse env %s: %w", key, err)
	}
	return value, nil
}
