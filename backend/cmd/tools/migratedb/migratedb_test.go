//go:build unit

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const timestampFormat = "20060102150405"

func TestCreate(t *testing.T) {
	dir := t.TempDir()
	before := time.Now().UTC().Truncate(time.Second)
	if err := create(dir, "add_users"); err != nil {
		t.Fatalf("create: %v", err)
	}
	after := time.Now().UTC()

	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read folder: %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("files: got %v, want one", files)
	}
	name := files[0].Name()
	timestamp, ok := strings.CutSuffix(name, "_add_users.sql")
	if !ok {
		t.Errorf("file name: got %q, want <timestamp>_add_users.sql", name)
	}
	created, err := time.Parse(timestampFormat, timestamp)
	if err != nil {
		t.Fatalf("timestamp: %v", err)
	}
	if created.Before(before) || created.After(after) {
		t.Errorf("timestamp: got %v, want between %v and %v", created, before, after)
	}
	content, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if want := "-- +goose Up\n\n-- +goose Down\n"; string(content) != want {
		t.Errorf("content: got %q, want %q", content, want)
	}
}

func TestCreate_EmptyName(t *testing.T) {
	dir := t.TempDir()
	err := create(dir, "")
	if err == nil {
		t.Fatal("expected error, got none")
	}
	if want := "the name is empty"; !strings.Contains(err.Error(), want) {
		t.Errorf("error: got %q, want it to contain %q", err, want)
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read folder: %v", err)
	}
	if len(files) != 0 {
		t.Errorf("files: got %v, want none", files)
	}
}

func TestCreate_ExistingFile(t *testing.T) {
	dir := t.TempDir()
	// The file's name has the second it's created in, so each of the next ones
	// is taken.
	now := time.Now().UTC()
	const content = "-- written before\n"
	var paths []string
	for i := range 30 {
		timestamp := now.Add(time.Duration(i) * time.Second).Format(timestampFormat)
		path := filepath.Join(dir, timestamp+"_add_users.sql")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write file: %v", err)
		}
		paths = append(paths, path)
	}
	if err := create(dir, "add_users"); !errors.Is(err, os.ErrExist) {
		t.Errorf("error: got %v, want os.ErrExist", err)
	}
	for _, path := range paths {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read file: %v", err)
		}
		if string(got) != content {
			t.Errorf("%s: got %q, want %q", path, got, content)
		}
	}
}

func TestRun_ConnectionErrorQuotesNoValue(t *testing.T) {
	for _, tt := range []struct {
		name string
		conn string
		want string
	}{
		{
			name: "can't be parsed",
			conn: "postgres://dbuser:hunter12@localhost:notaport/db",
			want: "parse connection string",
		},
		{
			// Read as port 1 of the host 127.0.0.1, where nothing listens,
			// and the database "hunter12@localhost/db".
			name: "slash in password",
			conn: "postgres://127.0.0.1:1/hunter12@localhost/db?sslmode=disable",
			want: "connect to the database",
		},
	} {
		for subcommand := range databaseSubcommands {
			t.Run(subcommand+" "+tt.name, func(t *testing.T) {
				var out bytes.Buffer
				err := run(&out, []string{subcommand, tt.conn})
				if err == nil {
					t.Fatal("expected error, got none")
				}
				msg := err.Error()
				if !strings.Contains(msg, tt.want) {
					t.Errorf("error: got %q, want it to contain %q", msg, tt.want)
				}
				if strings.Contains(msg+out.String(), "hunter12") {
					t.Errorf("error %q or output %q quotes the password", msg, &out)
				}
			})
		}
	}
}

func TestRun_Usage(t *testing.T) {
	const conn = "postgres://dbuser:hunter12@localhost/db"
	for _, tt := range []struct {
		name string
		args []string
	}{
		{name: "no arguments"},
		{name: "no subcommand", args: []string{conn}},
		{name: "no value", args: []string{"up"}},
		{name: "unknown subcommand", args: []string{"reset", conn}},
		{name: "swapped", args: []string{conn, "up"}},
		{name: "one too many", args: []string{"up", conn, conn}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			err := run(&out, tt.args)
			if !errors.Is(err, errUsage) {
				t.Fatalf("error: got %v, want errUsage", err)
			}
			if strings.Contains(err.Error()+out.String(), "hunter12") {
				t.Errorf("error %q or output %q quotes the password", err, &out)
			}
		})
	}
}
