package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/pressly/goose/v3"
)

// up applies all pending migrations and prints each, or says that none was
// pending. When one fails, it prints those applied before it.
func up(ctx context.Context, out io.Writer, args []string) (err error) {
	connection, err := parseConnectionFlag("up", args)
	if err != nil {
		return err
	}
	p, err := connect(connection)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, p.Close()) }()

	applied, err := p.Up(ctx)
	if partial, ok := errors.AsType[*goose.PartialError](err); ok {
		applied = partial.Applied
	}
	for _, migration := range applied {
		fmt.Fprintln(out, migration)
	}
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	if len(applied) == 0 {
		fmt.Fprintln(out, "no migrations to apply")
	}
	return nil
}
