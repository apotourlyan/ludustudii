//go:build unit

package main

import (
	"bytes"
	"errors"
	"flag"
	"strings"
	"testing"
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
			var out bytes.Buffer
			err := run(t.Context(), &out, tt.args)
			msg := assertUsageError(t, err, tt.want)
			for name, command := range commands {
				if !strings.Contains(msg, "\n  "+name+" ") || !strings.Contains(msg, command.description) {
					t.Errorf("error: got %q, want it to list %s with its description", msg, name)
				}
			}
			assertQuotesNoPassword(t, out.String(), err)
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
		for name := range commands {
			t.Run(name+" "+tt.name, func(t *testing.T) {
				var out bytes.Buffer
				err := run(t.Context(), &out, append([]string{name}, tt.args...))
				msg := assertUsageError(t, err, tt.want)
				if want := "usage: migratedb " + name + " <flags>\n  -"; !strings.Contains(msg, want) {
					t.Errorf("error: got %q, want it to contain %q", msg, want)
				}
				assertQuotesNoPassword(t, out.String(), err)
			})
		}
	}
}

// A command without -connection, such as create, refuses it as any other flag
// it doesn't know.
func TestRun_WrongConnectionString(t *testing.T) {
	for _, tt := range wrongConnectionStrings {
		for name := range commands {
			t.Run(name+" "+tt.name, func(t *testing.T) {
				var out bytes.Buffer
				err := run(t.Context(), &out, []string{name, "-connection", tt.connection})
				if err == nil {
					t.Fatal("expected error, got none")
				}
				assertQuotesNoPassword(t, out.String(), err)
			})
		}
	}
}

func TestParseFlags(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
		want string // in the error; none when empty
	}{
		{name: "every flag", args: []string{"-first", "1", "-second=2"}},
		{name: "one missing", args: []string{"-first", "1"}, want: "missing -second\n"},
		{name: "two missing", want: "missing -first, -second\n"},
		{name: "empty", args: []string{"-first", "", "-second", "2"}, want: "missing -first\n"},
		{name: "no value", args: []string{"-first", "1", "-second"}, want: "has no value\n"},
		{name: "stray argument last", args: []string{"-first", "1", "-second", "2", "3"}, want: "an argument isn't a flag\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			flags := flag.NewFlagSet("test", flag.ContinueOnError)
			first := flags.String("first", "", "the first")
			second := flags.String("second", "", "the second")
			err := parseFlags(flags, tt.args)
			if tt.want != "" {
				assertUsageError(t, err, tt.want)
				return
			}
			if err != nil {
				t.Fatalf("parse flags: %v", err)
			}
			if *first != "1" || *second != "2" {
				t.Errorf("flags: got %q and %q, want 1 and 2", *first, *second)
			}
		})
	}
}

// assertUsageError fails the test unless err is a usageError that contains
// want, and returns its message.
func assertUsageError(t *testing.T, err error, want string) string {
	t.Helper()
	if _, ok := errors.AsType[*usageError](err); !ok {
		t.Fatalf("error: got %v, want a usageError", err)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error: got %q, want it to contain %q", err, want)
	}
	return err.Error()
}

// assertQuotesNoPassword fails the test if what a command printed or its error
// has the password of the tests' connection strings.
func assertQuotesNoPassword(t *testing.T, out string, err error) {
	t.Helper()
	if strings.Contains(out+err.Error(), "hunter12") {
		t.Errorf("output %q or error %q quotes the password", out, err)
	}
}
