//go:build unit

package flags

import (
	"errors"
	"flag"
	"strings"
	"testing"

	"github.com/apotourlyan/ludustudii/cmd/tools/migratedb/usage"
)

func TestParseConnection(t *testing.T) {
	const want = "postgres://dbuser@localhost/db"
	got, err := ParseConnection("up", []string{"-connection", want})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got != want {
		t.Errorf("connection: got %q, want %q", got, want)
	}
}

func TestParseConnection_Missing(t *testing.T) {
	_, err := ParseConnection("up", nil)
	assertUsageError(t, err, "missing -connection\nusage: migratedb up <flags>\n  -connection ")
}

func TestParseDirAndName(t *testing.T) {
	dir, name, err := ParseDirAndName("create", []string{"-dir", "migrations", "-name", "add_users"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if dir != "migrations" || name != "add_users" {
		t.Errorf("dir and name: got %q and %q, want migrations and add_users", dir, name)
	}
}

func TestParseDirAndName_Missing(t *testing.T) {
	_, _, err := ParseDirAndName("create", nil)
	assertUsageError(t, err, "missing -dir, -name\nusage: migratedb create <flags>\n  -dir ")
}

func TestParse(t *testing.T) {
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
			set := flag.NewFlagSet("test", flag.ContinueOnError)
			first := set.String("first", "", "the first")
			second := set.String("second", "", "the second")
			err := parse(set, tt.args)
			if tt.want != "" {
				assertUsageError(t, err, tt.want)
				return
			}
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if *first != "1" || *second != "2" {
				t.Errorf("flags: got %q and %q, want 1 and 2", *first, *second)
			}
		})
	}
}

// assertUsageError fails the test unless err is a usage.Error that contains
// want.
func assertUsageError(t *testing.T, err error, want string) {
	t.Helper()
	if _, ok := errors.AsType[*usage.Error](err); !ok {
		t.Fatalf("error: got %v, want a usage.Error", err)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error: got %q, want it to contain %q", err, want)
	}
}
