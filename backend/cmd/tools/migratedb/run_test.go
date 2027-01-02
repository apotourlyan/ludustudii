//go:build unit

package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestUsage_NamesEverySubcommand(t *testing.T) {
	for name := range subcommands {
		if want := "\n  migratedb " + name + " <"; !strings.Contains(errUsage.Error(), want) {
			t.Errorf("usage: got %q, want it to contain %q", errUsage, want)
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
			err := run(t.Context(), &out, tt.args)
			if !errors.Is(err, errUsage) {
				t.Fatalf("error: got %v, want errUsage", err)
			}
			if strings.Contains(err.Error()+out.String(), "hunter12") {
				t.Errorf("error %q or output %q quotes the password", err, &out)
			}
		})
	}
}
