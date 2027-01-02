// Package commands has migratedb's commands, a file for each, and runs them.
// Nothing in it prints or exits: a command returns its text and its error.
package commands

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/apotourlyan/ludustudii/cmd/tools/migratedb/flags"
)

// command runs one of migratedb's commands with args, what follows its name,
// and returns the text to print, which can come with an error.
type command func(ctx context.Context, args []string) (string, error)

// commands holds every command by its name, with what the usage text says it
// does.
var commands = map[string]struct {
	run         command
	description string
}{
	"up":      {up, "apply all pending migrations"},
	"down":    {down, "roll back the latest migration"},
	"status":  {status, "list each migration, applied or pending"},
	"version": {version, "print the version of the latest migration applied"},
	"create":  {create, "create an empty migration file"},
}

// Run runs the command args start with, with the rest of them, and returns the
// text to print, which can come with an error. Arguments that can't be used are
// a flags.UsageError.
func Run(ctx context.Context, args []string) (string, error) {
	if len(args) == 0 {
		return "", &flags.UsageError{Problem: "no command", Usage: commandsUsage()}
	}
	cmd, ok := commands[args[0]]
	if !ok {
		return "", &flags.UsageError{Problem: "unknown command", Usage: commandsUsage()}
	}
	return cmd.run(ctx, args[1:])
}

// commandsUsage returns the usage text that lists the commands.
func commandsUsage() string {
	var usage strings.Builder
	usage.WriteString("usage: migratedb <command> <flags>")
	for _, name := range slices.Sorted(maps.Keys(commands)) {
		fmt.Fprintf(&usage, "\n  %-8s %s", name, commands[name].description)
	}
	return usage.String()
}
