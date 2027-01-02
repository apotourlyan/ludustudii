package main

import (
	"context"
	"fmt"
	"io"

	"github.com/pressly/goose/v3"
)

// down rolls back the latest migration and prints it. With none applied it
// says so, and doesn't fail.
func down(ctx context.Context, out io.Writer, p *goose.Provider) error {
	dbVersion, err := p.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("read the database's version: %w", err)
	}
	if dbVersion == 0 {
		fmt.Fprintln(out, "no migrations to roll back")
		return nil
	}
	migration, err := p.Down(ctx)
	if err != nil {
		// goose doesn't say which version has no file.
		return fmt.Errorf("roll back migration %d: %w", dbVersion, err)
	}
	fmt.Fprintln(out, migration)
	return nil
}
