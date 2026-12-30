//go:build unit

package env

import (
	"strings"
	"testing"
	"time"
)

func TestLoad_AppPort(t *testing.T) {
	for _, tt := range []struct {
		port string
		want string
	}{
		{port: "1", want: "1"},
		{port: "8080", want: "8080"},
		{port: "65535", want: "65535"},
		{port: "08080", want: "8080"},
	} {
		t.Run(tt.port, func(t *testing.T) {
			setRequired(t)
			t.Setenv(EnvAppPort, tt.port)

			v, err := Load()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if v.AppPort != tt.want {
				t.Errorf("port: got %q, want %q", v.AppPort, tt.want)
			}
		})
	}
}

func TestLoad_AppPortErrors(t *testing.T) {
	for _, port := range []string{"", "abc", "http", "0", "-1", "65536", "999999999999999999999999", " 8080", "8080 ", "+8080", "80.5", "0x1f90"} {
		t.Run(port, func(t *testing.T) {
			setRequired(t)
			t.Setenv(EnvAppPort, port)
			t.Setenv(EnvAppAPIDocs, "invalid")

			v, err := Load()
			if err == nil {
				t.Fatalf("expected error, got vars %+v", v)
			}
			if v != nil {
				t.Error("expected nil vars for invalid configuration")
			}
			for _, name := range []string{EnvAppPort, EnvAppAPIDocs} {
				if !strings.Contains(err.Error(), name) {
					t.Errorf("error %q does not mention %s", err, name)
				}
			}
		})
	}
}

func TestLoad_APIDocs(t *testing.T) {
	tests := []struct {
		val  string
		want bool
	}{
		{val: "", want: DefaultAppAPIDocs},
		{val: "true", want: true},
		{val: "1", want: true},
		{val: "TRUE", want: true},
		{val: "false", want: false},
		{val: "0", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.val, func(t *testing.T) {
			setRequired(t)
			t.Setenv(EnvAppAPIDocs, tt.val)

			v, err := Load()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if v.AppAPIDocs != tt.want {
				t.Errorf("api docs: got %v, want %v", v.AppAPIDocs, tt.want)
			}
		})
	}
}

func TestLoad_APIDocsError(t *testing.T) {
	setRequired(t)
	t.Setenv(EnvAppAPIDocs, "yes")

	v, err := Load()
	if err == nil {
		t.Fatalf("expected error, got vars %+v", v)
	}
	if !strings.Contains(err.Error(), EnvAppAPIDocs) {
		t.Errorf("error %q does not mention %s", err, EnvAppAPIDocs)
	}
}

func TestLoad_AppRanges(t *testing.T) {
	setRequired(t)
	// The lowest APP_WRITE_TIMEOUT is above the lowest APP_OPERATION_TIMEOUT,
	// which is above any other DB_STATEMENT_TIMEOUT.
	t.Setenv(EnvDBStatementTimeout, "0")
	t.Setenv(EnvAppOperationTimeout, "1ns")
	testRanges(t, []rangeCase{
		{EnvAppReadTimeout, "1ns", ""},
		{EnvAppReadTimeout, "0", "must be positive, got 0s"},
		{EnvAppReadTimeout, "-1ns", "must be positive, got -1ns"},
		{EnvAppWriteTimeout, "2ns", ""},
		{EnvAppWriteTimeout, "0", "must be positive, got 0s"},
		{EnvAppWriteTimeout, "-1ns", "must be positive, got -1ns"},
		{EnvAppOperationTimeout, "1ns", ""},
		{EnvAppOperationTimeout, "0", "must be positive, got 0s"},
		{EnvAppOperationTimeout, "-1ns", "must be positive, got -1ns"},
		{EnvAppIdleTimeout, "1ns", ""},
		{EnvAppIdleTimeout, "0", "must be positive, got 0s"},
		{EnvAppIdleTimeout, "-1ns", "must be positive, got -1ns"},
		{EnvAppShutdownTimeout, "1ns", ""},
		{EnvAppShutdownTimeout, "0", "must be positive, got 0s"},
		{EnvAppShutdownTimeout, "-1ns", "must be positive, got -1ns"},
		{EnvAppShutdownDrainDelay, "0", ""},
		{EnvAppShutdownDrainDelay, "-1ns", "must be 0 or more, got -1ns"},
	})
}

func TestLoad_ShutdownDrainDelay(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  time.Duration
	}{
		{"", 0},
		{"0s", 0},
		{"250ms", 250 * time.Millisecond},
		{"5s", 5 * time.Second},
	} {
		t.Run(tc.value, func(t *testing.T) {
			setRequired(t)
			t.Setenv(EnvAppShutdownDrainDelay, tc.value)
			v, err := Load()
			if err != nil {
				t.Fatal(err)
			}
			if v.AppShutdownDrainDelay != tc.want {
				t.Errorf("drain delay: %v, want %v", v.AppShutdownDrainDelay, tc.want)
			}
			for _, attr := range v.LogAttrs() {
				if attr.Key == EnvAppShutdownDrainDelay && attr.Value.Duration() == tc.want {
					return
				}
			}
			t.Fatal("effective drain delay not logged")
		})
	}
}

func TestLoad_ShutdownDrainDelayErrorsCollected(t *testing.T) {
	setRequired(t)
	t.Setenv(EnvAppShutdownDrainDelay, "later")
	t.Setenv(EnvAppReadTimeout, "invalid")
	t.Setenv(EnvAppPort, "invalid")
	v, err := Load()
	if v != nil || err == nil {
		t.Fatalf("configuration: %v, error: %v", v, err)
	}
	for _, name := range []string{EnvAppShutdownDrainDelay, EnvAppReadTimeout, EnvAppPort} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not mention %s", err, name)
		}
	}
}
