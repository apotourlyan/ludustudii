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
		EnvAppReadTimeout, EnvAppWriteTimeout, EnvAppOperationTimeout,
		EnvAppIdleTimeout, EnvAppShutdownTimeout, EnvAppShutdownDrainDelay,
		EnvAppAPIDocs,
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
		EnvAppPort, EnvAppReadTimeout, EnvAppWriteTimeout,
		EnvAppOperationTimeout, EnvAppIdleTimeout, EnvAppShutdownTimeout, EnvAppShutdownDrainDelay,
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

// The rules that order the timeouts, as Load reports them.
const (
	statementBelowOperation = EnvDBStatementTimeout + " must be below " + EnvAppOperationTimeout
	operationBelowWrite     = EnvAppOperationTimeout + " must be below " + EnvAppWriteTimeout
)

// setTimeouts sets the three timeouts the rules order. An empty one takes its
// default.
func setTimeouts(t *testing.T, statement, operation, write string) {
	t.Helper()
	t.Setenv(EnvDBStatementTimeout, statement)
	t.Setenv(EnvAppOperationTimeout, operation)
	t.Setenv(EnvAppWriteTimeout, write)
}

// assertRules checks that err reports the rules in want as broken, and no
// other rule that orders the timeouts.
func assertRules(t *testing.T, err error, want ...string) {
	t.Helper()
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	for _, rule := range []string{statementBelowOperation, operationBelowWrite} {
		if got, want := strings.Contains(msg, rule), slices.Contains(want, rule); got != want {
			t.Errorf("rule %q reported: got %t, want %t, in %q", rule, got, want, msg)
		}
	}
}

func TestLoad_TimeoutsInOrder(t *testing.T) {
	for _, tt := range []struct {
		name                        string
		statement, operation, write string
		// broken holds the rules Load reports, none when it accepts the
		// timeouts.
		broken []string
	}{
		{name: "defaults"},
		{name: "in order", statement: "998ms", operation: "999ms", write: "1s"},
		{name: "statement equal", statement: "1s", operation: "1s", write: "2s", broken: []string{statementBelowOperation}},
		{name: "statement above", statement: "2s", operation: "1s", write: "3s", broken: []string{statementBelowOperation}},
		{name: "operation equal", statement: "1s", operation: "2s", write: "2s", broken: []string{operationBelowWrite}},
		{name: "operation above", statement: "1s", operation: "3s", write: "2s", broken: []string{operationBelowWrite}},
		{name: "reversed", statement: "3s", operation: "2s", write: "1s", broken: []string{statementBelowOperation, operationBelowWrite}},
		{name: "no statement timeout", statement: "0", operation: "1ns", write: "2ns"},
		{name: "no statement timeout, operation equal", statement: "0", operation: "1s", write: "1s", broken: []string{operationBelowWrite}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setRequired(t)
			setTimeouts(t, tt.statement, tt.operation, tt.write)

			v, err := Load()
			if (err != nil) != (len(tt.broken) > 0) || (v == nil) != (err != nil) {
				t.Fatalf("configuration: %v, error: %v", v, err)
			}
			assertRules(t, err, tt.broken...)
		})
	}
}

// A broken rule across variables is reported together with the other
// variables' problems.
func TestLoad_RuleAcrossJoinedWithErrors(t *testing.T) {
	setRequired(t)
	setTimeouts(t, "10s", "5s", "20s")
	t.Setenv(EnvLogLevel, "verbose")

	v, err := Load()
	if v != nil || err == nil {
		t.Fatalf("configuration: %v, error: %v", v, err)
	}
	assertRules(t, err, statementBelowOperation)
	if !strings.Contains(err.Error(), EnvLogLevel) {
		t.Errorf("error %q does not mention %s", err, EnvLogLevel)
	}
}

// A rule across variables isn't checked when one of its variables failed on
// its own: the variable's own error is reported instead. Each case would
// break the rule if the failed variable counted as 0, or as its value.
func TestLoad_RuleAcrossSkippedForFailedVariable(t *testing.T) {
	for _, tt := range []struct {
		name                        string
		statement, operation, write string
		failed                      string
	}{
		{name: "write timeout doesn't parse", write: "soon", failed: EnvAppWriteTimeout},
		{name: "write timeout out of range", write: "0", failed: EnvAppWriteTimeout},
		{name: "operation timeout doesn't parse", operation: "soon", failed: EnvAppOperationTimeout},
		{name: "operation timeout out of range", operation: "0", failed: EnvAppOperationTimeout},
		{name: "statement timeout out of range", statement: "500us", operation: "100us", failed: EnvDBStatementTimeout},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setRequired(t)
			setTimeouts(t, tt.statement, tt.operation, tt.write)

			v, err := Load()
			if v != nil || err == nil {
				t.Fatalf("configuration: %v, error: %v", v, err)
			}
			if !strings.Contains(err.Error(), "parse env "+tt.failed) {
				t.Errorf("error %q does not mention %s", err, tt.failed)
			}
			assertRules(t, err)
		})
	}
}
