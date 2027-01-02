//go:build unit

package commands

import (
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
	text, err := Create(t.Context(), []string{"-dir", dir, "-name", "add_users"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if text != "" {
		t.Errorf("text: got %q, want none", text)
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

// The folder and the name are left out of the error, as any argument is.
func TestCreate_WrongFolder(t *testing.T) {
	const conn = "postgres://dbuser:hunter12@localhost/db"
	text, err := Create(t.Context(), []string{"-dir", filepath.Join(t.TempDir(), conn), "-name", conn})
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("error: got %v, want os.ErrNotExist", err)
	}
	if strings.Contains(text+err.Error(), "hunter12") {
		t.Errorf("text %q or error %q quotes the password", text, err)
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
	if _, err := Create(t.Context(), []string{"-dir", dir, "-name", "add_users"}); !errors.Is(err, os.ErrExist) {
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
