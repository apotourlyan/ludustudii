package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/apotourlyan/ludustudii/cmd/tools/migratedb/commands"
	"github.com/apotourlyan/ludustudii/cmd/tools/migratedb/usage"
)

// command runs one of migratedb's commands with args, what follows its name,
// and returns the text to print, which can come with an error.
type command func(ctx context.Context, args []string) (string, error)

// commandsByName holds every command, with what the usage text says it does.
var commandsByName = map[string]struct {
	run         command
	description string
}{
	"up":      {commands.Up, "apply all pending migrations"},
	"down":    {commands.Down, "roll back the latest migration"},
	"status":  {commands.Status, "list each migration, applied or pending"},
	"version": {commands.Version, "print the version of the latest migration applied"},
	"create":  {commands.Create, "create an empty migration file"},
}

// run runs the command args start with, with the rest of them, and returns the
// text to print, which can come with an error. Arguments that can't be used are
// a usage.Error.
func run(ctx context.Context, args []string) (string, error) {
	if len(args) == 0 {
		return "", &usage.Error{Problem: "no command", Usage: commandsUsage()}
	}
	cmd, ok := commandsByName[args[0]]
	if !ok {
		return "", &usage.Error{Problem: "unknown command", Usage: commandsUsage()}
	}
	return cmd.run(ctx, args[1:])
}

// commandsUsage returns the usage text that lists the commands.
func commandsUsage() string {
	var text strings.Builder
	text.WriteString("usage: migratedb <command> <flags>")
	for _, name := range slices.Sorted(maps.Keys(commandsByName)) {
		fmt.Fprintf(&text, "\n  %-8s %s", name, commandsByName[name].description)
	}
	return text.String()
}
