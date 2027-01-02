//go:build unit

package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/apotourlyan/ludustudii/cmd/tools/migratedb/usage"
)

func TestRun_NoSuchCommand(t *testing.T) {
	const conn = "postgres://dbuser:hunter12@localhost/db"
	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{name: "no arguments", want: "no command"},
		{name: "unknown", args: []string{"reset", "-connection", conn}, want: "unknown command"},
		{name: "connection string first", args: []string{conn, "up"}, want: "unknown command"},
		{name: "flag first", args: []string{"-connection", conn, "up"}, want: "unknown command"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			text, err := run(t.Context(), tt.args)
			msg := assertUsageError(t, err, tt.want)
			for name, command := range commandsByName {
				if !strings.Contains(msg, "\n  "+name+" ") || !strings.Contains(msg, command.description) {
					t.Errorf("error: got %q, want it to list %s with its description", msg, name)
				}
			}
			assertQuotesNoPassword(t, text, err)
		})
	}
}

// Every command refuses arguments it can't use, and shows its own flags.
func TestRun_WrongArguments(t *testing.T) {
	const conn = "postgres://dbuser:hunter12@localhost/db"
	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{name: "none", want: "missing -"},
		{name: "stray argument", args: []string{conn}, want: "an argument isn't a flag"},
		{name: "unknown flag", args: []string{"-unknown", conn}, want: "a flag is unknown"},
		{name: "unknown flag with its value", args: []string{"-unknown=" + conn}, want: "a flag is unknown"},
		{name: "connection string as a flag", args: []string{"-" + conn}, want: "a flag is unknown"},
		{name: "malformed flag", args: []string{"---" + conn}, want: "a flag is unknown"},
	} {
		for name := range commandsByName {
			t.Run(name+" "+tt.name, func(t *testing.T) {
				text, err := run(t.Context(), append([]string{name}, tt.args...))
				msg := assertUsageError(t, err, tt.want)
				if want := "usage: migratedb " + name + " <flags>\n  -"; !strings.Contains(msg, want) {
					t.Errorf("error: got %q, want it to contain %q", msg, want)
				}
				assertQuotesNoPassword(t, text, err)
			})
		}
	}
}

// A command without -connection, such as create, refuses it as any other flag
// it doesn't know.
func TestRun_WrongConnectionString(t *testing.T) {
	for _, tt := range []struct {
		name       string
		connection string
	}{
		{name: "can't be parsed", connection: "postgres://dbuser:hunter12@localhost:notaport/db"},
		// Port 1 of the host 127.0.0.1, and a database named after the rest.
		{name: "slash in password", connection: "postgres://127.0.0.1:1/hunter12@localhost/db?sslmode=disable"},
	} {
		for name := range commandsByName {
			t.Run(name+" "+tt.name, func(t *testing.T) {
				text, err := run(t.Context(), []string{name, "-connection", tt.connection})
				if err == nil {
					t.Fatal("expected error, got none")
				}
				assertQuotesNoPassword(t, text, err)
			})
		}
	}
}

// assertUsageError fails the test unless err is a usage.Error that contains
// want, and returns its message.
func assertUsageError(t *testing.T, err error, want string) string {
	t.Helper()
	if _, ok := errors.AsType[*usage.Error](err); !ok {
		t.Fatalf("error: got %v, want a usage.Error", err)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error: got %q, want it to contain %q", err, want)
	}
	return err.Error()
}

// assertQuotesNoPassword fails the test if the text a command returned or its
// error has the password of the tests' connection strings.
func assertQuotesNoPassword(t *testing.T, text string, err error) {
	t.Helper()
	if strings.Contains(text+err.Error(), "hunter12") {
		t.Errorf("text %q or error %q quotes the password", text, err)
	}
}
