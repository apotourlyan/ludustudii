package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/apotourlyan/ludustudii/cmd/tools/migratedb/db"
	"github.com/apotourlyan/ludustudii/cmd/tools/migratedb/flags"
	"github.com/pressly/goose/v3"
)

// Up applies all pending migrations and returns a line for each, or says that
// none was pending. When one fails, it returns both the lines of those applied
// before it and the error.
func Up(ctx context.Context, args []string) (text string, err error) {
	connection, err := flags.ParseConnection("up", args)
	if err != nil {
		return "", err
	}
	p, err := db.Connect(connection)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, p.Close()) }()

	applied, err := p.Up(ctx)
	if partial, ok := errors.AsType[*goose.PartialError](err); ok {
		applied = partial.Applied
	}
	var lines strings.Builder
	for _, migration := range applied {
		fmt.Fprintln(&lines, migration)
	}
	if err != nil {
		return lines.String(), fmt.Errorf("apply migrations: %w", err)
	}
	if len(applied) == 0 {
		return "no migrations to apply\n", nil
	}
	return lines.String(), nil
}
