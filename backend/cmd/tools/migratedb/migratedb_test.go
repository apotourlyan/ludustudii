//go:build unit

package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestRun_ConnectionErrorQuotesNoValue(t *testing.T) {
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
		for subcommand := range databaseSubcommands {
			t.Run(subcommand+" "+tt.name, func(t *testing.T) {
				var out bytes.Buffer
				err := run(&out, []string{subcommand, tt.conn})
				if err == nil {
					t.Fatal("expected error, got none")
				}
				msg := err.Error()
				if !strings.Contains(msg, tt.want) {
					t.Errorf("error: got %q, want it to contain %q", msg, tt.want)
				}
				if strings.Contains(msg+out.String(), "hunter12") {
					t.Errorf("error %q or output %q quotes the password", msg, &out)
				}
			})
		}
	}
}

func TestRun_Usage(t *testing.T) {
	const conn = "postgres://dbuser:hunter12@localhost/db"
	for _, tt := range []struct {
		name string
		args []string
	}{
		{name: "no arguments"},
		{name: "no subcommand", args: []string{conn}},
		{name: "no value", args: []string{"up"}},
		{name: "unknown subcommand", args: []string{"reset", conn}},
		{name: "swapped", args: []string{conn, "up"}},
		{name: "one too many", args: []string{"up", conn, conn}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			err := run(&out, tt.args)
			if !errors.Is(err, errUsage) {
				t.Fatalf("error: got %v, want errUsage", err)
			}
			if strings.Contains(err.Error()+out.String(), "hunter12") {
				t.Errorf("error %q or output %q quotes the password", err, &out)
			}
		})
	}
}
