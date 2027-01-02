package commands

import (
	"context"
	"errors"
	"fmt"

	"github.com/apotourlyan/ludustudii/cmd/tools/migratedb/db"
	"github.com/apotourlyan/ludustudii/cmd/tools/migratedb/flags"
	"github.com/pressly/goose/v3"
)

// down rolls back the latest migration and returns a line for it. With none
// applied it says so, and doesn't fail.
func down(ctx context.Context, args []string) (text string, err error) {
	connection, err := flags.ParseConnection("down", args)
	if err != nil {
		return "", err
	}
	p, err := db.Connect(connection)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, p.Close()) }()

	migration, err := p.Down(ctx)
	if errors.Is(err, goose.ErrNoNextVersion) {
		return "no migrations to roll back\n", nil
	}
	if err != nil {
		return "", fmt.Errorf("roll back the latest migration: %w", err)
	}
	return fmt.Sprintln(migration), nil
}
