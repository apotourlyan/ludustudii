package env

import (
	"log/slog"
	"runtime"
	"strconv"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/check"
	"github.com/apotourlyan/ludustudii/internal/kit/password"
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
// variables are decimal integers within argon2id's bounds, which
// kit/password sets: the memory here from its minimum for one lane, and
// checkAcross holds the minimum for every lane. AUTH_HASH_CONCURRENCY, the
// cap on concurrent password hashes, is a decimal integer of at least 1.
// AUTH_SESSION_IDLE_TIMEOUT, how long a session lasts unused, and
// AUTH_SESSION_ABSOLUTE_TIMEOUT, how long it lasts at most after its
// creation, use time.ParseDuration syntax; the idle one must be positive,
// and the absolute one at least 1s, since it is the cookie's Max-Age, in
// whole seconds. An idle timeout above the absolute one is accepted: it
// means there is no idle limit. AUTH_LOGIN_IP_LIMIT_COUNT login attempts are
// allowed per client IP every AUTH_LOGIN_IP_LIMIT_PERIOD, and
// AUTH_LOGIN_ACCOUNT_LIMIT_COUNT failed logins per account every
// AUTH_LOGIN_ACCOUNT_LIMIT_PERIOD, and AUTH_REGISTER_IP_LIMIT_COUNT
// registrations per client IP every AUTH_REGISTER_IP_LIMIT_PERIOD (ADR
// 0048); the counts are decimal integers of at least 1, and the periods use
// time.ParseDuration syntax and must be positive.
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

// loadAuth reads the AUTH_ variables and returns an error for each invalid
// one.
func loadAuth() (AuthVars, []error) {
	var errs []error
	v := AuthVars{
		AuthArgon2Memory: optional(&errs, EnvAuthArgon2Memory, DefaultAuthArgon2Memory,
			parseUint32, check.Between[uint32](password.MinMemory, password.MaxMemory)),
		AuthArgon2Iterations: optional(&errs, EnvAuthArgon2Iterations, DefaultAuthArgon2Iterations,
			parseUint32, check.Between[uint32](1, password.MaxIterations)),
		AuthArgon2Parallelism: optional(&errs, EnvAuthArgon2Parallelism, DefaultAuthArgon2Parallelism,
			parseUint8, check.AtLeast[uint8](1)),
		AuthArgon2SaltLength: optional(&errs, EnvAuthArgon2SaltLength, DefaultAuthArgon2SaltLength,
			parseUint32, check.Between[uint32](password.MinSaltLength, password.MaxSaltLength)),
		AuthArgon2KeyLength: optional(&errs, EnvAuthArgon2KeyLength, DefaultAuthArgon2KeyLength,
			parseUint32, check.Between[uint32](password.MinKeyLength, password.MaxKeyLength)),
		AuthHashConcurrency: optional(&errs, EnvAuthHashConcurrency, DefaultAuthHashConcurrency,
			strconv.Atoi, check.AtLeast(1)),
		AuthSessionIdleTimeout: optional(&errs, EnvAuthSessionIdleTimeout, DefaultAuthSessionIdleTimeout,
			time.ParseDuration, check.Positive),
		AuthSessionAbsoluteTimeout: optional(&errs, EnvAuthSessionAbsoluteTimeout, DefaultAuthSessionAbsoluteTimeout,
			time.ParseDuration, check.AtLeast(time.Second)),
		AuthLoginIPLimitCount: optional(&errs, EnvAuthLoginIPLimitCount, DefaultAuthLoginIPLimitCount,
			strconv.Atoi, check.AtLeast(1)),
		AuthLoginIPLimitPeriod: optional(&errs, EnvAuthLoginIPLimitPeriod, DefaultAuthLoginIPLimitPeriod,
			time.ParseDuration, check.Positive),
		AuthLoginAccountLimitCount: optional(&errs, EnvAuthLoginAccountLimitCount, DefaultAuthLoginAccountLimitCount,
			strconv.Atoi, check.AtLeast(1)),
		AuthLoginAccountLimitPeriod: optional(&errs, EnvAuthLoginAccountLimitPeriod, DefaultAuthLoginAccountLimitPeriod,
			time.ParseDuration, check.Positive),
		AuthRegisterIPLimitCount: optional(&errs, EnvAuthRegisterIPLimitCount, DefaultAuthRegisterIPLimitCount,
			strconv.Atoi, check.AtLeast(1)),
		AuthRegisterIPLimitPeriod: optional(&errs, EnvAuthRegisterIPLimitPeriod, DefaultAuthRegisterIPLimitPeriod,
			time.ParseDuration, check.Positive),
	}
	return v, errs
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
