package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"text/template"

	"github.com/pressly/goose/v3"
)

// migrationTemplate is the content of a file create writes: an empty Up and an
// empty Down part.
var migrationTemplate = template.Must(template.New("migration").Parse("-- +goose Up\n\n-- +goose Down\n"))

// create writes an empty migration file to the folder -dir, named with the time
// in UTC and -name. It returns no text: goose prints the file's path itself.
// It refuses only an empty name: goose turns anything but letters and digits
// into underscores. goose never overwrites a file.
func create(_ context.Context, args []string) (string, error) {
	flags := flag.NewFlagSet("create", flag.ContinueOnError)
	dir := flags.String("dir", "", "the folder to write the file to")
	name := flags.String("name", "", "the migration's name, such as add_users")
	if err := parseFlags(flags, args); err != nil {
		return "", err
	}
	err := goose.CreateWithTemplate(nil, *dir, migrationTemplate, *name, "sql")
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		// The error without the path, which repeats both arguments.
		err = pathErr.Err
	}
	if err != nil {
		return "", fmt.Errorf("create the migration file: %w", err)
	}
	return "", nil
}
