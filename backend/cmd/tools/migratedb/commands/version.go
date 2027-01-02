package commands

import (
	"context"
	"errors"
	"fmt"

	"github.com/apotourlyan/ludustudii/cmd/tools/migratedb/db"
	"github.com/apotourlyan/ludustudii/cmd/tools/migratedb/flags"
)

// Version returns the database's version, that of its latest migration, or 0
// when it has none.
func Version(ctx context.Context, args []string) (text string, err error) {
	connection, err := flags.ParseConnection("version", args)
	if err != nil {
		return "", err
	}
	p, err := db.Connect(connection)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, p.Close()) }()

	dbVersion, err := p.GetDBVersion(ctx)
	if err != nil {
		return "", fmt.Errorf("read the database's version: %w", err)
	}
	return fmt.Sprintln("database version:", dbVersion), nil
}
