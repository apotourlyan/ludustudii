//go:build unit

package env

import (
	"runtime"
	"strings"
	"testing"
)

var authNames = []string{
	EnvAuthArgon2Memory, EnvAuthArgon2Iterations, EnvAuthArgon2Parallelism,
	EnvAuthArgon2SaltLength, EnvAuthArgon2KeyLength, EnvAuthHashConcurrency,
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
}

func TestLoad_Auth(t *testing.T) {
	setRequired(t)
	clearAuth(t)
	for name, value := range map[string]string{
		EnvAuthArgon2Memory:      "64",
		EnvAuthArgon2Iterations:  "1",
		EnvAuthArgon2Parallelism: "2",
		EnvAuthArgon2SaltLength:  "32",
		EnvAuthArgon2KeyLength:   "64",
		EnvAuthHashConcurrency:   "3",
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

	attrs := map[string]string{}
	for _, a := range v.LogAttrs() {
		attrs[a.Key] = a.Value.String()
	}
	for name, want := range map[string]string{EnvAuthArgon2Memory: "64", EnvAuthArgon2KeyLength: "64", EnvAuthHashConcurrency: "3"} {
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
