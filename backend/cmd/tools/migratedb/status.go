package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/pressly/goose/v3"
)

// status lists the embedded migrations, each with the time it was applied or
// as pending.
func status(ctx context.Context, out io.Writer, p *goose.Provider) error {
	statuses, err := p.Status(ctx)
	if err != nil {
		return fmt.Errorf("read the migrations' status: %w", err)
	}
	const rowFormat = "%-24s  %s\n"
	fmt.Fprintf(out, rowFormat, "Applied at", "Migration")
	for _, migration := range statuses {
		appliedAt := "pending"
		if migration.State == goose.StateApplied {
			appliedAt = migration.AppliedAt.Format(time.ANSIC)
		}
		fmt.Fprintf(out, rowFormat, appliedAt, migration.Source.Path)
	}
	return nil
}
