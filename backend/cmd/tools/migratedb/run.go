package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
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

// usageError is the error of arguments that can't be used: what is wrong with
// them, and the usage text that says what to give. Neither repeats an
// argument, which can be a connection string, even in the wrong place.
type usageError struct {
	problem string
	usage   string
}

func (e *usageError) Error() string {
	return e.problem + "\n" + e.usage
}

// run runs the command args start with, with the rest of them.
func run(ctx context.Context, args []string) (string, error) {
	if len(args) == 0 {
		return "", &usageError{problem: "no command", usage: commandsUsage()}
	}
	cmd, ok := commands[args[0]]
	if !ok {
		return "", &usageError{problem: "unknown command", usage: commandsUsage()}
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

// parseFlags parses args, a command's, into flags, which has the command's
// name. Every flag is required, and nothing but flags may be given. Its error
// is a usageError that shows the flags, and never one of flag's own, which
// repeat an argument and which flag would also print.
func parseFlags(flags *flag.FlagSet, args []string) error {
	flags.SetOutput(io.Discard)
	if err := flags.Parse(args); err != nil {
		return &usageError{problem: "a flag is unknown or has no value", usage: flagsUsage(flags)}
	}
	if flags.NArg() > 0 {
		return &usageError{problem: "an argument isn't a flag", usage: flagsUsage(flags)}
	}
	var missing []string
	flags.VisitAll(func(f *flag.Flag) {
		if f.Value.String() == "" {
			missing = append(missing, "-"+f.Name)
		}
	})
	if len(missing) > 0 {
		return &usageError{problem: "missing " + strings.Join(missing, ", "), usage: flagsUsage(flags)}
	}
	return nil
}

// flagsUsage returns the usage text that lists a command's flags.
func flagsUsage(flags *flag.FlagSet) string {
	var usage strings.Builder
	fmt.Fprintf(&usage, "usage: migratedb %s <flags>\n", flags.Name())
	flags.SetOutput(&usage)
	flags.PrintDefaults()
	return strings.TrimSuffix(usage.String(), "\n")
}
