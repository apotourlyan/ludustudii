package env

import (
	"errors"
	"log/slog"
	"runtime"
	"time"
)

// Names of the AUTH_ environment variables.
const (
	EnvAuthArgon2Memory            = "AUTH_ARGON2_MEMORY"
	EnvAuthArgon2Iterations        = "AUTH_ARGON2_ITERATIONS"
	EnvAuthArgon2Parallelism       = "AUTH_ARGON2_PARALLELISM"
	EnvAuthArgon2SaltLength        = "AUTH_ARGON2_SALT_LENGTH"
	EnvAuthArgon2KeyLength         = "AUTH_ARGON2_KEY_LENGTH"
	EnvAuthHashConcurrency         = "AUTH_HASH_CONCURRENCY"
	EnvAuthSessionIdleTimeout      = "AUTH_SESSION_IDLE_TIMEOUT"
	EnvAuthSessionAbsoluteTimeout  = "AUTH_SESSION_ABSOLUTE_TIMEOUT"
	EnvAuthLoginIPLimitCount       = "AUTH_LOGIN_IP_LIMIT_COUNT"
	EnvAuthLoginIPLimitPeriod      = "AUTH_LOGIN_IP_LIMIT_PERIOD"
	EnvAuthLoginAccountLimitCount  = "AUTH_LOGIN_ACCOUNT_LIMIT_COUNT"
	EnvAuthLoginAccountLimitPeriod = "AUTH_LOGIN_ACCOUNT_LIMIT_PERIOD"
	EnvAuthRegisterIPLimitCount    = "AUTH_REGISTER_IP_LIMIT_COUNT"
	EnvAuthRegisterIPLimitPeriod   = "AUTH_REGISTER_IP_LIMIT_PERIOD"
)

// Values Load uses for optional AUTH_ variables that are unset or empty.
const (
	// The argon2id parameters are OWASP's minimum recommendation.
	DefaultAuthArgon2Memory      = 19456 // KiB
	DefaultAuthArgon2Iterations  = 2
	DefaultAuthArgon2Parallelism = 1
	DefaultAuthArgon2SaltLength  = 16
	DefaultAuthArgon2KeyLength   = 32

	// A session lasts a week unused and a month at most.
	DefaultAuthSessionIdleTimeout     = 7 * 24 * time.Hour
	DefaultAuthSessionAbsoluteTimeout = 30 * 24 * time.Hour

	// A client IP may try 10 logins a minute and 5 registrations an hour,
	// and an account may fail 5 logins every 15 minutes (ADR 0048).
	DefaultAuthLoginIPLimitCount       = 10
	DefaultAuthLoginIPLimitPeriod      = time.Minute
	DefaultAuthLoginAccountLimitCount  = 5
	DefaultAuthLoginAccountLimitPeriod = 15 * time.Minute
	DefaultAuthRegisterIPLimitCount    = 5
	DefaultAuthRegisterIPLimitPeriod   = time.Hour
)

// DefaultAuthHashConcurrency is the value Load uses for AUTH_HASH_CONCURRENCY
// when it is unset or empty: the number of CPUs. It is a variable, not a
// constant, because the CPU count is only known at startup.
var DefaultAuthHashConcurrency = runtime.NumCPU()

// AuthVars holds the AUTH_ variables, which are optional. The AUTH_ARGON2_
// variables are decimal integers within their field's type; Load doesn't
// check them against argon2id's bounds. AUTH_HASH_CONCURRENCY, the cap on
// concurrent password hashes, is a decimal integer; Load doesn't check that
// it is at least 1. AUTH_SESSION_IDLE_TIMEOUT, how long a session lasts
// unused, and AUTH_SESSION_ABSOLUTE_TIMEOUT, how long it lasts at most after
// its creation, use time.ParseDuration syntax; Load doesn't check that they
// are positive. AUTH_LOGIN_IP_LIMIT_COUNT login attempts are allowed per
// client IP every AUTH_LOGIN_IP_LIMIT_PERIOD, and
// AUTH_LOGIN_ACCOUNT_LIMIT_COUNT failed logins per account every
// AUTH_LOGIN_ACCOUNT_LIMIT_PERIOD, and AUTH_REGISTER_IP_LIMIT_COUNT
// registrations per client IP every AUTH_REGISTER_IP_LIMIT_PERIOD (ADR
// 0048); the counts are decimal integers and the periods use
// time.ParseDuration syntax, and Load doesn't check that they are positive.
type AuthVars struct {
	AuthArgon2Memory            uint32
	AuthArgon2Iterations        uint32
	AuthArgon2Parallelism       uint8
	AuthArgon2SaltLength        uint32
	AuthArgon2KeyLength         uint32
	AuthHashConcurrency         int
	AuthSessionIdleTimeout      time.Duration
	AuthSessionAbsoluteTimeout  time.Duration
	AuthLoginIPLimitCount       int
	AuthLoginIPLimitPeriod      time.Duration
	AuthLoginAccountLimitCount  int
	AuthLoginAccountLimitPeriod time.Duration
	AuthRegisterIPLimitCount    int
	AuthRegisterIPLimitPeriod   time.Duration
}

// loadAuth reads the AUTH_ variables and reports every invalid one, joined
// into one error.
func loadAuth() (AuthVars, error) {
	var v AuthVars
	var errs []error
	var err error

	v.AuthArgon2Memory, err = getEnvUint32(EnvAuthArgon2Memory, DefaultAuthArgon2Memory)
	errs = append(errs, err)

	v.AuthArgon2Iterations, err = getEnvUint32(EnvAuthArgon2Iterations, DefaultAuthArgon2Iterations)
	errs = append(errs, err)

	v.AuthArgon2Parallelism, err = getEnvUint8(EnvAuthArgon2Parallelism, DefaultAuthArgon2Parallelism)
	errs = append(errs, err)

	v.AuthArgon2SaltLength, err = getEnvUint32(EnvAuthArgon2SaltLength, DefaultAuthArgon2SaltLength)
	errs = append(errs, err)

	v.AuthArgon2KeyLength, err = getEnvUint32(EnvAuthArgon2KeyLength, DefaultAuthArgon2KeyLength)
	errs = append(errs, err)

	v.AuthHashConcurrency, err = getEnvInt(EnvAuthHashConcurrency, DefaultAuthHashConcurrency)
	errs = append(errs, err)

	v.AuthSessionIdleTimeout, err = getEnvDuration(EnvAuthSessionIdleTimeout, DefaultAuthSessionIdleTimeout)
	errs = append(errs, err)

	v.AuthSessionAbsoluteTimeout, err = getEnvDuration(EnvAuthSessionAbsoluteTimeout, DefaultAuthSessionAbsoluteTimeout)
	errs = append(errs, err)

	v.AuthLoginIPLimitCount, err = getEnvInt(EnvAuthLoginIPLimitCount, DefaultAuthLoginIPLimitCount)
	errs = append(errs, err)

	v.AuthLoginIPLimitPeriod, err = getEnvDuration(EnvAuthLoginIPLimitPeriod, DefaultAuthLoginIPLimitPeriod)
	errs = append(errs, err)

	v.AuthLoginAccountLimitCount, err = getEnvInt(EnvAuthLoginAccountLimitCount, DefaultAuthLoginAccountLimitCount)
	errs = append(errs, err)

	v.AuthLoginAccountLimitPeriod, err = getEnvDuration(EnvAuthLoginAccountLimitPeriod, DefaultAuthLoginAccountLimitPeriod)
	errs = append(errs, err)

	v.AuthRegisterIPLimitCount, err = getEnvInt(EnvAuthRegisterIPLimitCount, DefaultAuthRegisterIPLimitCount)
	errs = append(errs, err)

	v.AuthRegisterIPLimitPeriod, err = getEnvDuration(EnvAuthRegisterIPLimitPeriod, DefaultAuthRegisterIPLimitPeriod)
	errs = append(errs, err)

	return v, errors.Join(errs...)
}

// logAttrs returns the AUTH_ values as log attrs.
//
//nolint:sloglint // Preserve the exact environment variable names as log keys.
func (v *AuthVars) logAttrs() []slog.Attr {
	return []slog.Attr{
		slog.Uint64(EnvAuthArgon2Memory, uint64(v.AuthArgon2Memory)),
		slog.Uint64(EnvAuthArgon2Iterations, uint64(v.AuthArgon2Iterations)),
		slog.Uint64(EnvAuthArgon2Parallelism, uint64(v.AuthArgon2Parallelism)),
		slog.Uint64(EnvAuthArgon2SaltLength, uint64(v.AuthArgon2SaltLength)),
		slog.Uint64(EnvAuthArgon2KeyLength, uint64(v.AuthArgon2KeyLength)),
		slog.Int(EnvAuthHashConcurrency, v.AuthHashConcurrency),
		slog.Duration(EnvAuthSessionIdleTimeout, v.AuthSessionIdleTimeout),
		slog.Duration(EnvAuthSessionAbsoluteTimeout, v.AuthSessionAbsoluteTimeout),
		slog.Int(EnvAuthLoginIPLimitCount, v.AuthLoginIPLimitCount),
		slog.Duration(EnvAuthLoginIPLimitPeriod, v.AuthLoginIPLimitPeriod),
		slog.Int(EnvAuthLoginAccountLimitCount, v.AuthLoginAccountLimitCount),
		slog.Duration(EnvAuthLoginAccountLimitPeriod, v.AuthLoginAccountLimitPeriod),
		slog.Int(EnvAuthRegisterIPLimitCount, v.AuthRegisterIPLimitCount),
		slog.Duration(EnvAuthRegisterIPLimitPeriod, v.AuthRegisterIPLimitPeriod),
	}
}
