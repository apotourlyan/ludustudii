// Command migratedb applies the migrations embedded in it to the PostgreSQL
// database a connection string names, rolls them back and lists them. Its
// errors never print the connection string, which can hold a password. It also
// creates migration files, which needs no database.
//
// Usage, from the backend folder:
//
//	go run ./cmd/tools/migratedb up <connection string>
//	go run ./cmd/tools/migratedb down <connection string>
//	go run ./cmd/tools/migratedb status <connection string>
//	go run ./cmd/tools/migratedb create <migration name>
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"text/template"
	"time"

	"github.com/apotourlyan/ludustudii/internal/infra/rdb"
	"github.com/apotourlyan/ludustudii/migrations"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"
)

// errUsage is the error of arguments that aren't a subcommand and its value.
// It quotes none of them: one can be a connection string in the wrong place.
var errUsage = errors.New(`usage:
  migratedb up <connection string>      apply all pending migrations
  migratedb down <connection string>    roll back the latest migration
  migratedb status <connection string>  list each migration, applied or pending
  migratedb create <migration name>     create an empty migration file`)

// migrationsDir is the folder create writes to, from the backend folder.
const migrationsDir = "migrations"

// migrationTemplate is the content of a file create writes: an empty Up and an
// empty Down part.
var migrationTemplate = template.Must(template.New("migration").Parse("-- +goose Up\n\n-- +goose Down\n"))

// databaseSubcommands holds the subcommands that take a connection string, by
// name. Each prints its result to out.
var databaseSubcommands = map[string]func(ctx context.Context, out io.Writer, p *goose.Provider) error{
	"up":     up,
	"down":   down,
	"status": status,
}

func main() {
	err := run(os.Stdout, os.Args[1:])
	if errors.Is(err, errUsage) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "migratedb:", err)
		os.Exit(1)
	}
}

// run runs the subcommand args names, with the value that follows it.
func run(out io.Writer, args []string) error {
	if len(args) != 2 {
		return errUsage
	}
	if args[0] == "create" {
		return create(migrationsDir, args[1])
	}
	runSubcommand, ok := databaseSubcommands[args[0]]
	if !ok {
		return errUsage
	}
	connection := args[1]
	if err := rdb.CheckConnectionString(connection); err != nil {
		return err
	}
	db, err := rdb.Connect(rdb.Config{ConnectionString: connection})
	if err != nil {
		return connectError(err)
	}
	p, err := migrations.NewProvider(db)
	if err != nil {
		return errors.Join(fmt.Errorf("read migrations: %w", err), db.Close())
	}
	return errors.Join(runSubcommand(context.Background(), out, p), db.Close())
}

// create writes an empty migration file to dir, named with the time in UTC and
// name, and logs its path. It refuses only an empty name: goose turns anything
// but letters and digits into underscores. goose never overwrites a file.
func create(dir, name string) error {
	if name == "" {
		return errors.New("create migration: the name is empty")
	}
	return goose.CreateWithTemplate(nil, dir, migrationTemplate, name, "sql")
}

// connectError replaces err, from a connection that failed, with an error
// that quotes none of the connection string. pgx's names the host, the user
// and the database, and a "/" left unescaped in a password makes the rest of
// the password part of the database's name. The server's error code, if it
// answered, says what it refused.
func connectError(err error) error {
	const msg = "connect to the database: check that its server is running " +
		"and that the connection string is right"
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return fmt.Errorf("%s (SQLSTATE %s)", msg, pgErr.Code)
	}
	return errors.New(msg)
}

// up applies all pending migrations and prints each, then the version the
// database ends at. When one fails, it prints those applied before it.
func up(ctx context.Context, out io.Writer, p *goose.Provider) error {
	applied, err := p.Up(ctx)
	if partial, ok := errors.AsType[*goose.PartialError](err); ok {
		applied = partial.Applied
	}
	for _, migration := range applied {
		fmt.Fprintln(out, migration)
	}
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	if len(applied) == 0 {
		fmt.Fprintln(out, "no migrations to apply")
	}
	return printDBVersion(ctx, out, p)
}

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
