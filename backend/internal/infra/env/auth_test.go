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
		EnvAuthSessionAbsoluteTimeout:  "2h",
		EnvAuthLoginIPLimitCount:       "7",
		EnvAuthLoginIPLimitPeriod:      "30s",
		EnvAuthLoginAccountLimitCount:  "3",
		EnvAuthLoginAccountLimitPeriod: "20m",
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
	assertSessionTimeouts(t, v, time.Hour, 2*time.Hour)
	assertLoginIPLimit(t, v, 7, 30*time.Second)
	assertLoginAccountLimit(t, v, 3, 20*time.Minute)
	assertRegisterIPLimit(t, v, 50, time.Second)

	attrs := map[string]string{}
	for _, a := range v.LogAttrs() {
		attrs[a.Key] = a.Value.String()
	}
	for name, want := range map[string]string{
		EnvAuthArgon2Memory: "64", EnvAuthArgon2KeyLength: "64", EnvAuthHashConcurrency: "3",
		EnvAuthSessionIdleTimeout: "1h0m0s", EnvAuthSessionAbsoluteTimeout: "2h0m0s",
		EnvAuthLoginIPLimitCount: "7", EnvAuthLoginIPLimitPeriod: "30s",
		EnvAuthLoginAccountLimitCount: "3", EnvAuthLoginAccountLimitPeriod: "20m0s",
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
		// Cut to 32 bits, it would be 64, which is in range.
		{EnvAuthArgon2Memory, "4294967360", EnvAuthArgon2Memory},
		{EnvAuthArgon2Parallelism, "256", EnvAuthArgon2Parallelism},
		// Cut to 8 bits, it would be 1, which is in range.
		{EnvAuthArgon2Parallelism, "257", EnvAuthArgon2Parallelism},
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

// An AUTH_ARGON2_PARALLELISM above the highest, 255, doesn't parse, which
// TestLoad_AuthErrors covers.
func TestLoad_AuthRanges(t *testing.T) {
	setRequired(t)
	clearAuth(t)
	testRanges(t, []rangeCase{
		{EnvAuthArgon2Memory, "7", "must be 8 to 4194304, got 7"},
		{EnvAuthArgon2Memory, "8", ""},
		{EnvAuthArgon2Memory, "4194304", ""},
		{EnvAuthArgon2Memory, "4194305", "must be 8 to 4194304, got 4194305"},
		{EnvAuthArgon2Iterations, "0", "must be 1 to 1024, got 0"},
		{EnvAuthArgon2Iterations, "1", ""},
		{EnvAuthArgon2Iterations, "1024", ""},
		{EnvAuthArgon2Iterations, "1025", "must be 1 to 1024, got 1025"},
		{EnvAuthArgon2Parallelism, "0", "must be at least 1, got 0"},
		{EnvAuthArgon2Parallelism, "1", ""},
		{EnvAuthArgon2Parallelism, "255", ""},
		{EnvAuthArgon2SaltLength, "7", "must be 8 to 64, got 7"},
		{EnvAuthArgon2SaltLength, "8", ""},
		{EnvAuthArgon2SaltLength, "64", ""},
		{EnvAuthArgon2SaltLength, "65", "must be 8 to 64, got 65"},
		{EnvAuthArgon2KeyLength, "15", "must be 16 to 64, got 15"},
		{EnvAuthArgon2KeyLength, "16", ""},
		{EnvAuthArgon2KeyLength, "64", ""},
		{EnvAuthArgon2KeyLength, "65", "must be 16 to 64, got 65"},
		{EnvAuthHashConcurrency, "1", ""},
		{EnvAuthHashConcurrency, "0", "must be at least 1, got 0"},
		{EnvAuthHashConcurrency, "-1", "must be at least 1, got -1"},
		{EnvAuthSessionIdleTimeout, "1ns", ""},
		{EnvAuthSessionIdleTimeout, "0", "must be positive, got 0s"},
		{EnvAuthSessionIdleTimeout, "-1ns", "must be positive, got -1ns"},
		{EnvAuthSessionAbsoluteTimeout, "1s", ""},
		{EnvAuthSessionAbsoluteTimeout, "999ms", "must be at least 1s, got 999ms"},
		{EnvAuthSessionAbsoluteTimeout, "-1s", "must be at least 1s, got -1s"},
		{EnvAuthLoginIPLimitCount, "1", ""},
		{EnvAuthLoginIPLimitCount, "0", "must be at least 1, got 0"},
		{EnvAuthLoginIPLimitCount, "-1", "must be at least 1, got -1"},
		{EnvAuthLoginIPLimitPeriod, "1ns", ""},
		{EnvAuthLoginIPLimitPeriod, "0", "must be positive, got 0s"},
		{EnvAuthLoginIPLimitPeriod, "-1ns", "must be positive, got -1ns"},
		{EnvAuthLoginAccountLimitCount, "1", ""},
		{EnvAuthLoginAccountLimitCount, "0", "must be at least 1, got 0"},
		{EnvAuthLoginAccountLimitCount, "-1", "must be at least 1, got -1"},
		{EnvAuthLoginAccountLimitPeriod, "1ns", ""},
		{EnvAuthLoginAccountLimitPeriod, "0", "must be positive, got 0s"},
		{EnvAuthLoginAccountLimitPeriod, "-1ns", "must be positive, got -1ns"},
		{EnvAuthRegisterIPLimitCount, "1", ""},
		{EnvAuthRegisterIPLimitCount, "0", "must be at least 1, got 0"},
		{EnvAuthRegisterIPLimitCount, "-1", "must be at least 1, got -1"},
		{EnvAuthRegisterIPLimitPeriod, "1ns", ""},
		{EnvAuthRegisterIPLimitPeriod, "0", "must be positive, got 0s"},
		{EnvAuthRegisterIPLimitPeriod, "-1ns", "must be positive, got -1ns"},
	})
}

// An idle timeout above the absolute one means there is no idle limit.
func TestLoad_AuthIdleTimeoutAboveAbsolute(t *testing.T) {
	setRequired(t)
	clearAuth(t)
	t.Setenv(EnvAuthSessionIdleTimeout, "2h")
	t.Setenv(EnvAuthSessionAbsoluteTimeout, "1h")

	v, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertSessionTimeouts(t, v, 2*time.Hour, time.Hour)
}

func TestLoad_AuthArgon2MemoryPerLane(t *testing.T) {
	const rule = EnvAuthArgon2Memory + " must be at least 8 for each of " + EnvAuthArgon2Parallelism
	for _, tt := range []struct {
		name          string
		memory, lanes string
		// wantErr is part of the error Load returns, empty when it accepts
		// the values.
		wantErr string
	}{
		{name: "lowest for two lanes", memory: "16", lanes: "2"},
		{name: "below for two lanes", memory: "15", lanes: "2", wantErr: rule + ", got 15 and 2"},
		{name: "lowest for the most lanes", memory: "2040", lanes: "255"},
		{name: "below for the most lanes", memory: "2039", lanes: "255", wantErr: rule + ", got 2039 and 255"},
		// The rule isn't checked for a variable that failed on its own.
		{name: "memory out of range", memory: "7", lanes: "2", wantErr: "parse env " + EnvAuthArgon2Memory},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setRequired(t)
			clearAuth(t)
			t.Setenv(EnvAuthArgon2Memory, tt.memory)
			t.Setenv(EnvAuthArgon2Parallelism, tt.lanes)

			v, err := Load()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error, got vars %+v", v)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q does not contain %q", err, tt.wantErr)
			}
			if !strings.HasPrefix(tt.wantErr, rule) && strings.Contains(err.Error(), rule) {
				t.Errorf("error %q reports the rule for a variable that failed", err)
			}
		})
	}
}
