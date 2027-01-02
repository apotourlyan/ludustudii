package main

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// version prints the database's version, that of its latest migration, or 0
// when it has none.
func version(ctx context.Context, out io.Writer, args []string) (err error) {
	connection, err := parseConnectionFlag("version", args)
	if err != nil {
		return err
	}
	p, err := connect(connection)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, p.Close()) }()

	latest, err := p.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("read the database's version: %w", err)
	}
	fmt.Fprintln(out, "database version:", latest)
	return nil
}
