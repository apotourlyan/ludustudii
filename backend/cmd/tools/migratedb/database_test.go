//go:build unit

package main

import (
	"strings"
	"testing"
)

// wrongConnectionStrings holds connection strings that connect fails on, each
// with the password hunter12, and what its error says.
var wrongConnectionStrings = []struct {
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
		// Read as port 1 of the host 127.0.0.1, where nothing listens, and the
		// database "hunter12@localhost/db".
		name:       "slash in password",
		connection: "postgres://127.0.0.1:1/hunter12@localhost/db?sslmode=disable",
		want:       "connect to the database",
	},
}

func TestConnect_WrongConnectionString(t *testing.T) {
	for _, tt := range wrongConnectionStrings {
		t.Run(tt.name, func(t *testing.T) {
			_, err := connect(tt.connection)
			if err == nil {
				t.Fatal("expected error, got none")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error: got %q, want it to contain %q", err, tt.want)
			}
			assertQuotesNoPassword(t, "", err)
		})
	}
}

func TestParseConnectionFlag(t *testing.T) {
	const want = "postgres://dbuser@localhost/db"
	got, err := parseConnectionFlag("up", []string{"-connection", want})
	if err != nil {
		t.Fatalf("parse connection flag: %v", err)
	}
	if got != want {
		t.Errorf("connection: got %q, want %q", got, want)
	}
}
