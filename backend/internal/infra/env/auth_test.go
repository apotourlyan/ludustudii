//go:build unit

package env

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

var authNames = []string{
	EnvAuthArgon2Memory, EnvAuthArgon2Iterations, EnvAuthArgon2Parallelism,
	EnvAuthArgon2SaltLength, EnvAuthArgon2KeyLength, EnvAuthHashConcurrency,
	EnvAuthSessionIdleTimeout, EnvAuthSessionAbsoluteTimeout,
	EnvAuthLoginIPLimitCount, EnvAuthLoginIPLimitPeriod,
	EnvAuthLoginAccountLimitCount, EnvAuthLoginAccountLimitPeriod,
	EnvAuthRegisterIPLimitCount, EnvAuthRegisterIPLimitPeriod,
}

// clearAuth unsets the AUTH_ variables, which the devcontainer sets to cheap
// development values.
func clearAuth(t *testing.T) {
	t.Helper()
	for _, name := range authNames {
		t.Setenv(name, "")
	}
}

// argon2 holds the AUTH_ARGON2_ fields of Vars, so they compare as one value
// and a failure prints each by name.
type argon2 struct {
	Memory      uint32
	Iterations  uint32
	Parallelism uint8
	SaltLength  uint32
	KeyLength   uint32
}

func assertArgon2(t *testing.T, v *Vars, want argon2) {
	t.Helper()
	got := argon2{v.AuthArgon2Memory, v.AuthArgon2Iterations, v.AuthArgon2Parallelism, v.AuthArgon2SaltLength, v.AuthArgon2KeyLength}
	if got != want {
		t.Errorf("argon2id: got %+v, want %+v", got, want)
	}
}

// The production values are in effect by default: tests elsewhere use cheap
// ones (ADR 0046).
func TestLoad_AuthDefaults(t *testing.T) {
	setRequired(t)
	clearAuth(t)

	v, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertArgon2(t, v, argon2{Memory: 19456, Iterations: 2, Parallelism: 1, SaltLength: 16, KeyLength: 32})
	if got, want := v.AuthHashConcurrency, runtime.NumCPU(); got != want {
		t.Errorf("hash concurrency: got %d, want %d", got, want)
	}
	assertSessionTimeouts(t, v, 7*24*time.Hour, 30*24*time.Hour)
	assertLoginIPLimit(t, v, 10, time.Minute)
	assertLoginAccountLimit(t, v, 5, 15*time.Minute)
	assertRegisterIPLimit(t, v, 5, time.Hour)
}

func assertLoginIPLimit(t *testing.T, v *Vars, count int, period time.Duration) {
	t.Helper()
	if v.AuthLoginIPLimitCount != count || v.AuthLoginIPLimitPeriod != period {
		t.Errorf("login IP limit: got %d per %v, want %d per %v",
			v.AuthLoginIPLimitCount, v.AuthLoginIPLimitPeriod, count, period)
	}
}

func assertLoginAccountLimit(t *testing.T, v *Vars, count int, period time.Duration) {
	t.Helper()
	if v.AuthLoginAccountLimitCount != count || v.AuthLoginAccountLimitPeriod != period {
		t.Errorf("login account limit: got %d per %v, want %d per %v",
			v.AuthLoginAccountLimitCount, v.AuthLoginAccountLimitPeriod, count, period)
	}
}

func assertRegisterIPLimit(t *testing.T, v *Vars, count int, period time.Duration) {
	t.Helper()
	if v.AuthRegisterIPLimitCount != count || v.AuthRegisterIPLimitPeriod != period {
		t.Errorf("register IP limit: got %d per %v, want %d per %v",
			v.AuthRegisterIPLimitCount, v.AuthRegisterIPLimitPeriod, count, period)
	}
}

func assertSessionTimeouts(t *testing.T, v *Vars, idle, absolute time.Duration) {
	t.Helper()
	if v.AuthSessionIdleTimeout != idle || v.AuthSessionAbsoluteTimeout != absolute {
		t.Errorf("session timeouts: got idle %v, absolute %v; want %v, %v",
			v.AuthSessionIdleTimeout, v.AuthSessionAbsoluteTimeout, idle, absolute)
	}
}

func TestLoad_Auth(t *testing.T) {
	setRequired(t)
	clearAuth(t)
	for name, value := range map[string]string{
		EnvAuthArgon2Memory:            "64",
		EnvAuthArgon2Iterations:        "1",
		EnvAuthArgon2Parallelism:       "2",
		EnvAuthArgon2SaltLength:        "32",
		EnvAuthArgon2KeyLength:         "64",
		EnvAuthHashConcurrency:         "3",
		EnvAuthSessionIdleTimeout:      "1h",
		EnvAuthSessionAbsoluteTimeout:  "0s",
		EnvAuthLoginIPLimitCount:       "0",
		EnvAuthLoginIPLimitPeriod:      "30s",
		EnvAuthLoginAccountLimitCount:  "3",
		EnvAuthLoginAccountLimitPeriod: "-1h",
		EnvAuthRegisterIPLimitCount:    "50",
		EnvAuthRegisterIPLimitPeriod:   "1s",
	} {
		t.Setenv(name, value)
	}

	v, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertArgon2(t, v, argon2{Memory: 64, Iterations: 1, Parallelism: 2, SaltLength: 32, KeyLength: 64})
	if got := v.AuthHashConcurrency; got != 3 {
		t.Errorf("hash concurrency: got %d, want 3", got)
	}
	// A zero timeout loads: domain.NewSessionPolicy rejects it at startup.
	assertSessionTimeouts(t, v, time.Hour, 0)
	// So does a zero count: ratelimit.NewKeyed rejects it at startup.
	assertLoginIPLimit(t, v, 0, 30*time.Second)
	// And a negative period.
	assertLoginAccountLimit(t, v, 3, -time.Hour)
	assertRegisterIPLimit(t, v, 50, time.Second)

	attrs := map[string]string{}
	for _, a := range v.LogAttrs() {
		attrs[a.Key] = a.Value.String()
	}
	for name, want := range map[string]string{
		EnvAuthArgon2Memory: "64", EnvAuthArgon2KeyLength: "64", EnvAuthHashConcurrency: "3",
		EnvAuthSessionIdleTimeout: "1h0m0s", EnvAuthSessionAbsoluteTimeout: "0s",
		EnvAuthLoginIPLimitCount: "0", EnvAuthLoginIPLimitPeriod: "30s",
		EnvAuthLoginAccountLimitCount: "3", EnvAuthLoginAccountLimitPeriod: "-1h0m0s",
		EnvAuthRegisterIPLimitCount: "50", EnvAuthRegisterIPLimitPeriod: "1s",
	} {
		if attrs[name] != want {
			t.Errorf("log attr %s: got %q, want %q", name, attrs[name], want)
		}
	}
}

func TestLoad_AuthErrors(t *testing.T) {
	for _, tt := range []struct{ name, value, mention string }{
		{EnvAuthArgon2Memory, "lots", EnvAuthArgon2Memory},
		{EnvAuthArgon2Memory, "4294967296", EnvAuthArgon2Memory},
		{EnvAuthArgon2Parallelism, "256", EnvAuthArgon2Parallelism},
		{EnvAuthArgon2SaltLength, "-1", EnvAuthArgon2SaltLength},
		{EnvAuthHashConcurrency, "many", EnvAuthHashConcurrency},
		{EnvAuthSessionIdleTimeout, "7d", EnvAuthSessionIdleTimeout},
		{EnvAuthSessionAbsoluteTimeout, "30", EnvAuthSessionAbsoluteTimeout},
		{EnvAuthLoginIPLimitCount, "ten", EnvAuthLoginIPLimitCount},
		{EnvAuthLoginIPLimitCount, "1.5", EnvAuthLoginIPLimitCount},
		{EnvAuthLoginIPLimitPeriod, "1", EnvAuthLoginIPLimitPeriod},
		{EnvAuthLoginAccountLimitCount, "5/15m", EnvAuthLoginAccountLimitCount},
		{EnvAuthLoginAccountLimitPeriod, "15 minutes", EnvAuthLoginAccountLimitPeriod},
		{EnvAuthRegisterIPLimitCount, "5/1h", EnvAuthRegisterIPLimitCount},
		{EnvAuthRegisterIPLimitPeriod, "1 hour", EnvAuthRegisterIPLimitPeriod},
	} {
		t.Run(tt.name+"="+tt.value, func(t *testing.T) {
			setRequired(t)
			clearAuth(t)
			t.Setenv(tt.name, tt.value)
			t.Setenv(EnvAppAPIDocs, "invalid")

			v, err := Load()
			if err == nil {
				t.Fatalf("expected error, got vars %+v", v)
			}
			for _, want := range []string{tt.mention, EnvAppAPIDocs} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %s", err, want)
				}
			}
		})
	}
}
