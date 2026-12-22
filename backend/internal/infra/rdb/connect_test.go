//go:build unit

package rdb

import (
	"strings"
	"testing"
	"time"
)

func TestConnect_StatementTimeoutErrors(t *testing.T) {
	for _, timeout := range []time.Duration{-time.Second, -1, 1, time.Millisecond - 1} {
		t.Run(timeout.String(), func(t *testing.T) {
			// Connect fails before it parses the connection string, so it never
			// dials the host.
			db, err := Connect(Options{
				ConnectionString: "postgres://user@unreachable.invalid/db",
				StatementTimeout: timeout,
			})
			if err == nil {
				_ = db.Close()
				t.Fatal("expected error, got none")
			}
			if !strings.Contains(err.Error(), "statement timeout") {
				t.Errorf("error %q does not mention the statement timeout", err)
			}
		})
	}
}
