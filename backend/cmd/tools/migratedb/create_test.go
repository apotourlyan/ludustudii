//go:build unit

package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const timestampFormat = "20060102150405"

// useTempMigrationsDir changes to a temporary folder with an empty migrations
// folder in it, so that create writes there.
func useTempMigrationsDir(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.Mkdir(migrationsDir, 0o700); err != nil {
		t.Fatalf("make migrations folder: %v", err)
	}
}

func TestCreate(t *testing.T) {
	useTempMigrationsDir(t)
	before := time.Now().UTC().Truncate(time.Second)
	if err := create(t.Context(), io.Discard, "add_users"); err != nil {
		t.Fatalf("create: %v", err)
	}
	after := time.Now().UTC()

	files, err := os.ReadDir(migrationsDir)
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
	content, err := os.ReadFile(filepath.Join(migrationsDir, name))
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if want := "-- +goose Up\n\n-- +goose Down\n"; string(content) != want {
		t.Errorf("content: got %q, want %q", content, want)
	}
}

func TestCreate_EmptyName(t *testing.T) {
	useTempMigrationsDir(t)
	err := create(t.Context(), io.Discard, "")
	if err == nil {
		t.Fatal("expected error, got none")
	}
	if want := "the name is empty"; !strings.Contains(err.Error(), want) {
		t.Errorf("error: got %q, want it to contain %q", err, want)
	}
	files, err := os.ReadDir(migrationsDir)
	if err != nil {
		t.Fatalf("read folder: %v", err)
	}
	if len(files) != 0 {
		t.Errorf("files: got %v, want none", files)
	}
}

func TestCreate_ExistingFile(t *testing.T) {
	useTempMigrationsDir(t)
	// The file's name has the second it's created in, so each of the next ones
	// is taken.
	now := time.Now().UTC()
	const content = "-- written before\n"
	var paths []string
	for i := range 30 {
		timestamp := now.Add(time.Duration(i) * time.Second).Format(timestampFormat)
		path := filepath.Join(migrationsDir, timestamp+"_add_users.sql")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write file: %v", err)
		}
		paths = append(paths, path)
	}
	if err := create(t.Context(), io.Discard, "add_users"); !errors.Is(err, os.ErrExist) {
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
