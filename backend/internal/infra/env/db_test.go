//go:build unit

package env

import (
	"strings"
	"testing"
	"time"
)

func TestLoad_DBStatementTimeout(t *testing.T) {
	for _, tt := range []struct {
		val  string
		want time.Duration
	}{
		{val: "", want: DefaultDBStatementTimeout},
		{val: "250ms", want: 250 * time.Millisecond},
		{val: "0", want: 0},
		{val: "1ms", want: time.Millisecond},
	} {
		t.Run(tt.val, func(t *testing.T) {
			setRequired(t)
			t.Setenv(EnvDBStatementTimeout, tt.val)

			v, err := Load()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if v.DBStatementTimeout != tt.want {
				t.Errorf("statement timeout: got %s, want %s", v.DBStatementTimeout, tt.want)
			}
		})
	}
}

func TestLoad_DBStatementTimeoutErrors(t *testing.T) {
	for _, tt := range []struct {
		val       string
		wantRange bool
	}{
		{val: "10", wantRange: false},
		{val: "-1ns", wantRange: true},
		{val: "-1s", wantRange: true},
		{val: "1ns", wantRange: true},
		{val: "999us", wantRange: true},
	} {
		t.Run(tt.val, func(t *testing.T) {
			setRequired(t)
			t.Setenv(EnvDBStatementTimeout, tt.val)

			v, err := Load()
			if err == nil {
				t.Fatalf("expected error, got vars %+v", v)
			}
			if !strings.Contains(err.Error(), EnvDBStatementTimeout) {
				t.Errorf("error %q does not mention %s", err, EnvDBStatementTimeout)
			}
			// A value that didn't parse gets no range error.
			if got := strings.Contains(err.Error(), "at least 1ms"); got != tt.wantRange {
				t.Errorf("range error: got %t, want %t, in %q", got, tt.wantRange, err)
			}
		})
	}
}

func TestVars_LogAttrs_QueryPassword(t *testing.T) {
	setRequired(t)
	t.Setenv(EnvDBConnectionString, "postgres://localhost:5432/db?user=user&password=secret&sslmode=disable")

	v, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	found := false
	for _, a := range v.LogAttrs() {
		if a.Key != EnvDBConnectionString {
			continue
		}
		found = true
		got := a.Value.String()
		if strings.Contains(got, "secret") {
			t.Errorf("%s not redacted: %q", EnvDBConnectionString, got)
		}
		if !strings.Contains(got, "sslmode=disable") {
			t.Errorf("%s lost other query parameters: %q", EnvDBConnectionString, got)
		}
	}
	if !found {
		t.Fatal("missing DB_CONNECTION log attribute")
	}
}
