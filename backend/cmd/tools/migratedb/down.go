package main

import (
	"context"
	"fmt"
	"io"

	"github.com/pressly/goose/v3"
)

// down rolls back the latest migration and prints it, then the version the
// database ends at. With none applied it says so, and doesn't fail.
func down(ctx context.Context, out io.Writer, p *goose.Provider) error {
	version, err := p.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("read the database's version: %w", err)
	}
	if version == 0 {
		fmt.Fprintln(out, "no migrations to roll back")
		return printDBVersion(ctx, out, p)
	}
	migration, err := p.Down(ctx)
	if err != nil {
		// goose doesn't say which version has no file.
		return fmt.Errorf("roll back migration %d: %w", version, err)
	}
	fmt.Fprintln(out, migration)
	return printDBVersion(ctx, out, p)
}
