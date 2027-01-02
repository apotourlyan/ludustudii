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

// create writes an empty migration file to migrationsDir, named with the time
// in UTC and name; goose logs its path. It refuses only an empty name: goose
// turns anything but letters and digits into underscores. goose never
// overwrites a file.
func create(_ context.Context, _ io.Writer, name string) error {
	if name == "" {
		return errors.New("create migration: the name is empty")
	}
	return goose.CreateWithTemplate(nil, migrationsDir, migrationTemplate, name, "sql")
}
