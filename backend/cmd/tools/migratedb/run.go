package main

import (
	"context"
	"errors"
	"io"
)

// subcommand runs one of migratedb's subcommands with arg, the value that
// follows its name, and prints its result to out.
type subcommand func(ctx context.Context, out io.Writer, arg string) error

// subcommands holds every subcommand by its name.
var subcommands = map[string]subcommand{
	"up":      withDatabase(up),
	"down":    withDatabase(down),
	"status":  withDatabase(status),
	"version": withDatabase(version),
	"create":  withDir(migrationsDir, create),
}

// errUsage is the error of arguments that aren't a subcommand and its value.
// It quotes none of them: one can be a connection string in the wrong place.
var errUsage = errors.New(`usage:
  migratedb up <connection string>       apply all pending migrations
  migratedb down <connection string>     roll back the latest migration
  migratedb status <connection string>   list each migration, applied or pending
  migratedb version <connection string>  print the version of the latest migration applied
  migratedb create <migration name>      create an empty migration file`)

// run runs the subcommand args names, with the value that follows it.
func run(ctx context.Context, out io.Writer, args []string) error {
	if len(args) != 2 {
		return errUsage
	}
	execute, ok := subcommands[args[0]]
	if !ok {
		return errUsage
	}
	return execute(ctx, out, args[1])
}
