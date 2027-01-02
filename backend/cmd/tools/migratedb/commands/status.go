package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/apotourlyan/ludustudii/cmd/tools/migratedb/db"
	"github.com/apotourlyan/ludustudii/cmd/tools/migratedb/flags"
	"github.com/pressly/goose/v3"
)

// Status returns a table of the embedded migrations, each with the time it was
// applied or as pending.
func Status(ctx context.Context, args []string) (text string, err error) {
	connection, err := flags.ParseConnection("status", args)
	if err != nil {
		return "", err
	}
	p, err := db.Connect(connection)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, p.Close()) }()

	statuses, err := p.Status(ctx)
	if err != nil {
		return "", fmt.Errorf("read the migrations' status: %w", err)
	}
	const rowFormat = "%-24s  %s\n"
	var table strings.Builder
	fmt.Fprintf(&table, rowFormat, "Applied at", "Migration")
	for _, migration := range statuses {
		appliedAt := "pending"
		if migration.State == goose.StateApplied {
			appliedAt = migration.AppliedAt.Format(time.ANSIC)
		}
		fmt.Fprintf(&table, rowFormat, appliedAt, migration.Source.Path)
	}
	return table.String(), nil
}
