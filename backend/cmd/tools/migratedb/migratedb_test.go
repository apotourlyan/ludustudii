//go:build unit

package main

import (
	"strings"
	"testing"
)

func TestMigrate_ErrorQuotesNoValue(t *testing.T) {
	for _, tt := range []struct {
		name string
		conn string
		want string
	}{
		{
			name: "can't be parsed",
			conn: "postgres://dbuser:hunter12@localhost:notaport/db",
			want: "parse connection string",
		},
		{
			// Read as port 1 of the host 127.0.0.1, where nothing listens,
			// and the database "hunter12@localhost/db".
			name: "slash in password",
			conn: "postgres://127.0.0.1:1/hunter12@localhost/db?sslmode=disable",
			want: "connect to the database",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := migrate(tt.conn)
			if err == nil {
				t.Fatal("expected error, got none")
			}
			msg := err.Error()
			if !strings.Contains(msg, tt.want) {
				t.Errorf("error: got %q, want it to contain %q", msg, tt.want)
			}
			if strings.Contains(msg, "hunter12") {
				t.Errorf("error %q quotes the password", msg)
			}
		})
	}
}
