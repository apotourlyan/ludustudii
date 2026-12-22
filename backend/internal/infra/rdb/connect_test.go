//go:build unit

package rdb

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestCheckConnectionString(t *testing.T) {
	for _, conn := range []string{
		"postgres://dbuser:hunter12@localhost:5432/db?sslmode=disable",
		"postgresql://localhost:5432/db",
	} {
		if err := CheckConnectionString(conn); err != nil {
			t.Errorf("%q: unexpected error: %v", conn, err)
		}
	}
}

func TestCheckConnectionString_ErrorQuotesNoValue(t *testing.T) {
	for _, tt := range []struct {
		name string
		conn string
		// parts holds parts of the value the error must not quote.
		parts []string
	}{
		{
			name:  "bad port",
			conn:  "postgres://dbuser:hunter12@localhost:notaport/db",
			parts: []string{"hunter12"},
		},
		{
			name:  "space in host",
			conn:  "postgres://dbuser:hunter12@local host:5432/db",
			parts: []string{"hunter12"},
		},
		{
			name:  "slash in password",
			conn:  "postgres://dbuser:hunter/twelve@localhost:5432/db",
			parts: []string{"hunter", "twelve"},
		},
		{
			name:  "percent in password",
			conn:  "postgres://dbuser:hunter%zztwelve@localhost:5432/db",
			parts: []string{"hunter", "%zz", "twelve"},
		},
		{
			name:  "no scheme",
			conn:  "dbuser:hunter12@localhost:5432/db",
			parts: []string{"dbuser", "hunter12"},
		},
		{
			name:  "query password and bad port",
			conn:  "postgres://localhost:notaport/db?password=hunter12",
			parts: []string{"hunter12"},
		},
		{
			name:  "query password and invalid sslmode",
			conn:  "postgres://localhost:5432/db?password=hunter12&sslmode=bogus",
			parts: []string{"hunter12"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckConnectionString(tt.conn)
			if err == nil {
				t.Fatal("expected error, got none")
			}
			msg := err.Error()
			if !strings.Contains(msg, "connection string") {
				t.Errorf("error %q does not name the connection string", msg)
			}
			for _, part := range tt.parts {
				if strings.Contains(msg, part) {
					t.Errorf("error %q quotes %q of the value", msg, part)
				}
			}
			// No error the chain carries may hold the value either.
			if _, ok := errors.AsType[*pgconn.ParseConfigError](err); ok {
				t.Errorf("error %q wraps pgx's parse error", msg)
			}
		})
	}
}

func TestConnect_ConnectionStringError(t *testing.T) {
	const conn = "postgres://localhost:5432/db?password=hunter12&sslmode=bogus"
	db, err := Connect(Options{ConnectionString: conn})
	if err == nil {
		_ = db.Close()
		t.Fatal("expected error, got none")
	}
	if want := CheckConnectionString(conn); !errors.Is(err, want) {
		t.Errorf("error: got %q, want %q", err, want)
	}
}
