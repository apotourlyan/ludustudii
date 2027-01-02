//go:build integration

package db

import (
	"net/url"
	"strings"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/testkit"
)

func TestConnect_WrongPassword(t *testing.T) {
	t.Parallel()
	conn, err := url.Parse(testkit.ConnectionString(t))
	if err != nil {
		t.Fatal("parse DB_TEST_CONNECTION: not a URL")
	}
	conn.User = url.UserPassword(conn.User.Username(), "hunter12")
	_, err = Connect(conn.String())
	if err == nil {
		t.Fatal("expected error, got none")
	}
	if want := "SQLSTATE 28P01"; !strings.Contains(err.Error(), want) {
		t.Errorf("error: got %q, want it to contain %q", err, want)
	}
	if strings.Contains(err.Error(), "hunter12") {
		t.Errorf("error %q quotes the password", err)
	}
}
