package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/pressly/goose/v3"
)

// down rolls back the latest migration and prints it. With none applied it
// says so, and doesn't fail.
func down(ctx context.Context, out io.Writer, args []string) (err error) {
	connection, err := parseConnectionFlag("down", args)
	if err != nil {
		return err
	}
	p, err := connect(connection)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, p.Close()) }()

	migration, err := p.Down(ctx)
	if errors.Is(err, goose.ErrNoNextVersion) {
		fmt.Fprintln(out, "no migrations to roll back")
		return nil
	}
	if err != nil {
		return fmt.Errorf("roll back the latest migration: %w", err)
	}
	fmt.Fprintln(out, migration)
	return nil
}
