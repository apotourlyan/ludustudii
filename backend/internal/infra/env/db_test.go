//go:build unit

package env

import (
	"strings"
	"testing"
)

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
