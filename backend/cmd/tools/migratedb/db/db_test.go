//go:build unit

package db

import (
	"strings"
	"testing"
)

func TestConnect_WrongConnectionString(t *testing.T) {
	for _, tt := range []struct {
		name       string
		connection string
		want       string
	}{
		{
			name:       "can't be parsed",
			connection: "postgres://dbuser:hunter12@localhost:notaport/db",
			want:       "parse connection string",
		},
		{
			// Read as port 1 of the host 127.0.0.1, where nothing listens,
			// and the database "hunter12@localhost/db".
			name:       "slash in password",
			connection: "postgres://127.0.0.1:1/hunter12@localhost/db?sslmode=disable",
			want:       "connect to the database",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Connect(tt.connection)
			if err == nil {
				t.Fatal("expected error, got none")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error: got %q, want it to contain %q", err, tt.want)
			}
			if strings.Contains(err.Error(), "hunter12") {
				t.Errorf("error %q quotes the password", err)
			}
		})
	}
}
