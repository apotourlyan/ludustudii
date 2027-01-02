package main

import (
	"context"
	"fmt"
	"io"

	"github.com/pressly/goose/v3"
)

// printDBVersion prints the database's version, that of its latest migration,
// or 0 when it has none.
func printDBVersion(ctx context.Context, out io.Writer, p *goose.Provider) error {
	version, err := p.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("read the database's version: %w", err)
	}
	fmt.Fprintln(out, "database version:", version)
	return nil
}
