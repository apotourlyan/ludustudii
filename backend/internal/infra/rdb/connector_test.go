//go:build unit

package rdb

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// hangingConnector is a connector whose connections never open: Connect
// returns its context's error once the context ends.
type hangingConnector struct{}

func (hangingConnector) Driver() driver.Driver { return nil }

func (hangingConnector) Connect(ctx context.Context) (driver.Conn, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// Opening a connection ends after the timeout, or with the caller's context
// when that ends first. With a timeout of 0, it has only the caller's.
func TestWithTimeout(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name                  string
		timeout, caller, want time.Duration
	}{
		{name: "timeout first", timeout: time.Second, caller: time.Minute, want: time.Second},
		{name: "caller first", timeout: time.Minute, caller: time.Second, want: time.Second},
		{name: "no timeout", timeout: 0, caller: time.Hour, want: time.Hour},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), tt.caller)
				defer cancel()
				start := time.Now()
				_, err := withTimeout(hangingConnector{}, tt.timeout).Connect(ctx)
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("error: got %v, want %v", err, context.DeadlineExceeded)
				}
				if elapsed := time.Since(start); elapsed != tt.want {
					t.Errorf("took %v, want %v", elapsed, tt.want)
				}
			})
		})
	}
}

// database/sql closes a connector that has a Close, which timeoutConnector
// would hide. pgx's has none; if a later version does, this fails.
func TestTimeoutConnector_HidesNoClose(t *testing.T) {
	t.Parallel()
	config, err := pgx.ParseConfig("postgres://localhost:5432/db")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := stdlib.GetConnector(*config).(io.Closer); ok {
		t.Error("pgx's connector has a Close, which timeoutConnector must pass on")
	}
}
