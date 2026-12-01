//go:build unit

package env

import (
	"strings"
	"testing"
)

// setRequired sets the vars Load needs and clears the vars under test so the
// host environment cannot leak into a test.
func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv(EnvDBConnectionString, "postgres://user:secret@localhost:5432/db")
	t.Setenv(EnvAppPort, "8080")
	t.Setenv(EnvAppAPIDocs, "")
	t.Setenv(EnvAppShutdownDrainDelay, "")
	t.Setenv(EnvLogLevel, "")
	t.Setenv(EnvLogFormat, "")
}

func TestVars_LogAttrs(t *testing.T) {
	setRequired(t)
	t.Setenv(EnvLogLevel, "warn")
	t.Setenv(EnvLogFormat, "text")
	t.Setenv(EnvAppAPIDocs, "true")

	v, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := map[string]string{}
	for _, a := range v.LogAttrs() {
		got[a.Key] = a.Value.String()
	}
	if got[EnvDBConnectionString] == "" || strings.Contains(got[EnvDBConnectionString], "secret") {
		t.Errorf("%s not redacted: %q", EnvDBConnectionString, got[EnvDBConnectionString])
	}
	if got[EnvLogLevel] != "WARN" {
		t.Errorf("%s: got %q, want %q", EnvLogLevel, got[EnvLogLevel], "WARN")
	}
	if got[EnvLogFormat] != "text" {
		t.Errorf("%s: got %q, want %q", EnvLogFormat, got[EnvLogFormat], "text")
	}
	if got[EnvAppAPIDocs] != "true" {
		t.Errorf("%s: got %q, want %q", EnvAppAPIDocs, got[EnvAppAPIDocs], "true")
	}
}

// Load reports the invalid variables of every area together, not only those
// of the first failing area.
func TestLoad_ErrorsFromAllAreasJoined(t *testing.T) {
	setRequired(t)
	t.Setenv(EnvDBConnectionString, "mysql://localhost:3306/db")
	t.Setenv(EnvAppReadTimeout, "soon")
	t.Setenv(EnvLogLevel, "verbose")
	t.Setenv(EnvAuthArgon2Iterations, "many")

	v, err := Load()
	if v != nil || err == nil {
		t.Fatalf("configuration: %v, error: %v", v, err)
	}
	for _, name := range []string{EnvDBConnectionString, EnvAppReadTimeout, EnvLogLevel, EnvAuthArgon2Iterations} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not mention %s", err, name)
		}
	}
}
