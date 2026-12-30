package rdb

import (
	"context"
	"database/sql/driver"
	"time"
)

// timeoutConnector is a driver.Connector that gives each connection a timeout
// for opening, in total: the lookup of the host's name, every address it
// tries, and TLS and authentication on each (ADR 0077). pgx's own
// ConnectTimeout counts per address and leaves out the lookup.
//
// database/sql needs the timeout for a connection it opens in the background,
// for callers waiting for one: it opens it without their deadlines, and one
// that never opens would keep its place in the pool.
//
// It hides any other method of the connector it wraps, such as a Close,
// which database/sql would call. pgx's connector has none.
type timeoutConnector struct {
	driver.Connector
	timeout time.Duration
}

// withTimeout returns c with timeout for opening each connection, or c itself
// when timeout is 0.
func withTimeout(c driver.Connector, timeout time.Duration) driver.Connector {
	if timeout == 0 {
		return c
	}
	return timeoutConnector{Connector: c, timeout: timeout}
}

// Connect opens a connection within the timeout, or by ctx's end if that
// comes first. The connection outlives the timeout: pgx uses the context only
// to open it.
func (c timeoutConnector) Connect(ctx context.Context) (driver.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.Connector.Connect(ctx)
}
