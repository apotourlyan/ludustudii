//go:build unit

package env

import (
	"slices"
	"strings"
	"testing"
)

// setRequired sets the vars Load needs and clears the vars under test so the
// host environment cannot leak into a test.
func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv(EnvDBConnectionString, "postgres://user:secret@localhost:5432/db")
	for _, name := range []string{
		EnvDBMaxOpenConns, EnvDBMaxIdleConns, EnvDBConnMaxLifetime,
		EnvDBConnMaxIdleTime, EnvDBStatementTimeout,
		EnvAppReadTimeout, EnvAppWriteTimeout, EnvAppIdleTimeout,
		EnvAppShutdownTimeout, EnvAppShutdownDrainDelay, EnvAppAPIDocs,
	} {
		t.Setenv(name, "")
	}
	t.Setenv(EnvAppPort, "8080")
	t.Setenv(EnvLogLevel, "")
	t.Setenv(EnvLogFormat, "")
}

// rangeCase is a value on one side of a bound of the variable name. reason is
// why Load rejects it, empty when Load accepts it.
type rangeCase struct{ name, value, reason string }

// testRanges loads each case's variable, with the required variables set and
// the others as the caller left them, and checks that Load accepts the value,
// or rejects it with that one error, which names the variable.
func testRanges(t *testing.T, cases []rangeCase) {
	t.Helper()
	for _, tt := range cases {
		t.Run(tt.name+"="+tt.value, func(t *testing.T) {
			t.Setenv(tt.name, tt.value)

			v, err := Load()
			if tt.reason == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error, got vars %+v", v)
			}
			if want := "parse env " + tt.name + ": " + tt.reason; err.Error() != want {
				t.Errorf("error: got %q, want %q", err, want)
			}
		})
	}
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

// Load reports every variable out of range, from every area, together, and no
// rule across variables, since each one's variables failed on their own.
func TestLoad_RangeErrorsFromAllAreasJoined(t *testing.T) {
	setRequired(t)
	names := slices.Concat([]string{
		EnvDBMaxOpenConns, EnvDBMaxIdleConns, EnvDBConnMaxLifetime,
		EnvDBConnMaxIdleTime, EnvDBStatementTimeout,
		EnvAppPort, EnvAppReadTimeout, EnvAppWriteTimeout, EnvAppIdleTimeout,
		EnvAppShutdownTimeout, EnvAppShutdownDrainDelay,
	}, authNames, telemetryNames, eventsNames)
	for _, name := range names {
		value := "0"
		if name == EnvDBStatementTimeout || name == EnvAppShutdownDrainDelay {
			value = "-1ns" // They accept 0.
		}
		t.Setenv(name, value)
	}

	v, err := Load()
	if err == nil {
		t.Fatalf("expected error, got vars %+v", v)
	}
	lines := strings.Split(err.Error(), "\n")
	if len(lines) != len(names) {
		t.Errorf("got %d errors, want one for each of %d variables:\n%v", len(lines), len(names), err)
	}
	for _, name := range names {
		if !slices.ContainsFunc(lines, func(line string) bool {
			return strings.HasPrefix(line, "parse env "+name+": must be ")
		}) {
			t.Errorf("no range error names %s:\n%v", name, err)
		}
	}
}

// brokenStatementTimeoutRule reports whether err reports the rule that
// DB_STATEMENT_TIMEOUT is below APP_WRITE_TIMEOUT as broken.
func brokenStatementTimeoutRule(err error) bool {
	return err != nil && strings.Contains(err.Error(),
		EnvDBStatementTimeout+" must be below "+EnvAppWriteTimeout)
}

func TestLoad_StatementTimeoutBelowWriteTimeout(t *testing.T) {
	for _, tt := range []struct {
		name      string
		statement string
		write     string
		wantErr   bool
	}{
		{name: "defaults", statement: "", write: "", wantErr: false},
		{name: "below", statement: "999ms", write: "1s", wantErr: false},
		{name: "equal", statement: "1s", write: "1s", wantErr: true},
		{name: "above", statement: "2s", write: "1s", wantErr: true},
		{name: "no statement timeout", statement: "0", write: "1s", wantErr: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv(EnvDBStatementTimeout, tt.statement)
			t.Setenv(EnvAppWriteTimeout, tt.write)

			v, err := Load()
			if tt.wantErr {
				if v != nil || !brokenStatementTimeoutRule(err) {
					t.Fatalf("configuration: %v, error: %v; want the rule broken", v, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

// A broken rule across variables is reported together with the other
// variables' problems.
func TestLoad_RuleAcrossJoinedWithErrors(t *testing.T) {
	setRequired(t)
	t.Setenv(EnvDBStatementTimeout, "10s")
	t.Setenv(EnvAppWriteTimeout, "5s")
	t.Setenv(EnvLogLevel, "verbose")

	v, err := Load()
	if v != nil || !brokenStatementTimeoutRule(err) {
		t.Fatalf("configuration: %v, error: %v; want the rule broken", v, err)
	}
	if !strings.Contains(err.Error(), EnvLogLevel) {
		t.Errorf("error %q does not mention %s", err, EnvLogLevel)
	}
}

// A rule across variables isn't checked when one of its variables failed on
// its own: the variable's own error is reported instead.
func TestLoad_RuleAcrossSkippedForFailedVariable(t *testing.T) {
	for _, tt := range []struct {
		name      string
		statement string
		write     string
		failed    string
	}{
		{name: "write timeout doesn't parse", statement: "5s", write: "soon", failed: EnvAppWriteTimeout},
		{name: "write timeout out of range", statement: "5s", write: "0", failed: EnvAppWriteTimeout},
		{name: "statement timeout doesn't parse", statement: "later", write: "1ms", failed: EnvDBStatementTimeout},
		{name: "statement timeout out of range", statement: "500us", write: "100us", failed: EnvDBStatementTimeout},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv(EnvDBStatementTimeout, tt.statement)
			t.Setenv(EnvAppWriteTimeout, tt.write)

			v, err := Load()
			if v != nil || err == nil {
				t.Fatalf("configuration: %v, error: %v", v, err)
			}
			if !strings.Contains(err.Error(), tt.failed) {
				t.Errorf("error %q does not mention %s", err, tt.failed)
			}
			if brokenStatementTimeoutRule(err) {
				t.Errorf("error %q reports the rule for a variable that failed", err)
			}
		})
	}
}
