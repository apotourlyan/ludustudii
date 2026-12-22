//go:build unit

package env

import (
	"os"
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

func TestLoad_DBConnection(t *testing.T) {
	for _, scheme := range []string{"postgres", "postgresql"} {
		t.Run(scheme, func(t *testing.T) {
			val := scheme + "://localhost:5432/db"
			setRequired(t)
			t.Setenv(EnvDBConnectionString, val)

			v, err := Load()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if v.DBConnectionString != val {
				t.Errorf("connection string: got %q, want %q", v.DBConnectionString, val)
			}
		})
	}
}

func TestLoad_DBConnectionNotSet(t *testing.T) {
	for _, tt := range []struct {
		name  string
		unset bool
	}{
		{name: "unset", unset: true},
		{name: "empty", unset: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv(EnvDBConnectionString, "")
			if tt.unset {
				if err := os.Unsetenv(EnvDBConnectionString); err != nil {
					t.Fatal(err)
				}
			}

			v, err := Load()
			if err == nil {
				t.Fatalf("expected error, got vars %+v", v)
			}
			// It is reported once, as not set.
			want := "get env " + EnvDBConnectionString + ": not set"
			if err.Error() != want {
				t.Errorf("error: got %q, want %q", err, want)
			}
		})
	}
}

func TestLoad_DBConnectionErrorQuotesNoValue(t *testing.T) {
	for _, tt := range []struct {
		name string
		val  string
		// parts holds parts of the value the error must not quote.
		parts []string
	}{
		{
			name:  "bad port",
			val:   "postgres://dbuser:hunter12@localhost:notaport/db",
			parts: []string{"hunter12"},
		},
		{
			name:  "space in host",
			val:   "postgres://dbuser:hunter12@local host:5432/db",
			parts: []string{"hunter12"},
		},
		{
			name:  "slash in password",
			val:   "postgres://dbuser:hunter/twelve@localhost:5432/db",
			parts: []string{"hunter", "twelve"},
		},
		{
			name:  "percent in password",
			val:   "postgres://dbuser:hunter%zztwelve@localhost:5432/db",
			parts: []string{"hunter", "%zz", "twelve"},
		},
		{
			name:  "no scheme",
			val:   "dbuser:hunter12@localhost:5432/db",
			parts: []string{"dbuser", "hunter12"},
		},
		{
			name:  "query password and bad port",
			val:   "postgres://localhost:notaport/db?password=hunter12",
			parts: []string{"hunter12"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv(EnvDBConnectionString, tt.val)

			v, err := Load()
			if err == nil {
				t.Fatalf("expected error, got vars %+v", v)
			}
			msg := err.Error()
			if !strings.Contains(msg, EnvDBConnectionString) {
				t.Errorf("error %q does not name %s", msg, EnvDBConnectionString)
			}
			if !strings.Contains(msg, "postgres://") {
				t.Errorf("error %q does not name the form %s must have", msg, EnvDBConnectionString)
			}
			for _, part := range tt.parts {
				if strings.Contains(msg, part) {
					t.Errorf("error %q quotes %q of the value", msg, part)
				}
			}
			// A value that isn't such a URL gets only that error.
			if n := strings.Count(msg, EnvDBConnectionString); n != 1 {
				t.Errorf("error %q names %s %d times, want once", msg, EnvDBConnectionString, n)
			}
		})
	}
}

func TestLoad_DBConnectionParameterError(t *testing.T) {
	setRequired(t)
	t.Setenv(EnvDBConnectionString, "postgres://localhost:5432/db?password=hunter12&sslmode=bogus")
	t.Setenv(EnvDBMaxOpenConns, "ten")

	v, err := Load()
	if err == nil {
		t.Fatalf("expected error, got vars %+v", v)
	}
	msg := err.Error()
	if !strings.Contains(msg, "parse env "+EnvDBConnectionString+": ") {
		t.Errorf("error %q does not name %s", msg, EnvDBConnectionString)
	}
	// It is reported with every other problem.
	if !strings.Contains(msg, EnvDBMaxOpenConns) {
		t.Errorf("error %q does not name %s", msg, EnvDBMaxOpenConns)
	}
	for _, part := range []string{"hunter12", "bogus"} {
		if strings.Contains(msg, part) {
			t.Errorf("error %q quotes %q of the value", msg, part)
		}
	}
}

func TestLoad_DBConnectionPGEnvError(t *testing.T) {
	setRequired(t)
	t.Setenv(EnvDBConnectionString, "postgres://dbuser:hunter12@localhost:5432/db")
	// pgx fills in the sslmode the value leaves out from PGSSLMODE.
	t.Setenv("PGSSLMODE", "bogus")

	v, err := Load()
	if err == nil {
		t.Fatalf("expected error, got vars %+v", v)
	}
	msg := err.Error()
	if !strings.HasPrefix(msg, "parse env "+EnvDBConnectionString+": ") {
		t.Errorf("error %q does not name %s", msg, EnvDBConnectionString)
	}
	if !strings.Contains(msg, "PG*") {
		t.Errorf("error %q does not name the PG* variables", msg)
	}
	for _, part := range []string{"hunter12", "bogus"} {
		if strings.Contains(msg, part) {
			t.Errorf("error %q quotes %q", msg, part)
		}
	}
}

func TestVars_LogAttrs_QueryPassword(t *testing.T) {
	for _, tt := range []struct {
		name  string
		query string
		// secrets holds the values the logged connection string must not
		// show.
		secrets []string
	}{
		{
			name:    "password",
			query:   "password=hunter12",
			secrets: []string{"hunter12"},
		},
		{
			name:    "sslpassword",
			query:   "sslpassword=keypass34",
			secrets: []string{"keypass34"},
		},
		{
			name:    "both",
			query:   "password=hunter12&sslpassword=keypass34",
			secrets: []string{"hunter12", "keypass34"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv(EnvDBConnectionString,
				"postgres://localhost:5432/db?user=user&"+tt.query+"&sslmode=disable")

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
				for _, secret := range tt.secrets {
					if strings.Contains(got, secret) {
						t.Errorf("%s shows %q: %q", EnvDBConnectionString, secret, got)
					}
				}
				if !strings.Contains(got, "sslmode=disable") {
					t.Errorf("%s lost other query parameters: %q", EnvDBConnectionString, got)
				}
			}
			if !found {
				t.Fatal("missing DB_CONNECTION log attribute")
			}
		})
	}
}
