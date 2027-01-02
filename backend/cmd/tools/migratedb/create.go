package main

import (
	"context"
	"errors"
	"io"
	"text/template"

	"github.com/pressly/goose/v3"
)

// migrationsDir is the folder create writes to, from the backend folder.
const migrationsDir = "migrations"

// migrationTemplate is the content of a file create writes: an empty Up and an
// empty Down part.
var migrationTemplate = template.Must(template.New("migration").Parse("-- +goose Up\n\n-- +goose Down\n"))

// withDir makes a subcommand whose argument is a migration's name from execute,
// which also gets dir, the folder to write the migration's file to.
func withDir(dir string, execute func(dir, name string) error) subcommand {
	return func(_ context.Context, _ io.Writer, name string) error {
		return execute(dir, name)
	}
}

// create writes an empty migration file to dir, named with the time in UTC and
// name; goose logs its path. It refuses only an empty name: goose turns
// anything but letters and digits into underscores. goose never overwrites a
// file.
func create(dir, name string) error {
	if name == "" {
		return errors.New("create migration: the name is empty")
	}
	return goose.CreateWithTemplate(nil, dir, migrationTemplate, name, "sql")
}
