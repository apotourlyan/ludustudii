package rdb

import (
	"context"
	"database/sql/driver"
	"time"
)

// limitedConnector is a driver.Connector that gives each connection a limit
// to open in, in total: the lookup of the host's name, every address it
// tries, and TLS and authentication on each (ADR 0077). pgx's own
// ConnectTimeout counts per address and leaves out the lookup.
//
// database/sql needs the limit for a connection it opens in the background,
// for callers waiting for one: it opens it without their deadlines, and one
// that never opens would keep its place in the pool.
//
// It hides any other method of the connector it wraps, such as a Close,
// which database/sql would call. pgx's connector has none.
type limitedConnector struct {
	driver.Connector
	limit time.Duration
}

// limitConnector returns c with limit for opening each connection, or c
// itself when limit is 0.
func limitConnector(c driver.Connector, limit time.Duration) driver.Connector {
	if limit == 0 {
		return c
	}
	return limitedConnector{Connector: c, limit: limit}
}

// Connect opens a connection within the limit, or by ctx's end if that comes
// first. The connection outlives the limit: pgx uses the context only to
// open it.
func (c limitedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, c.limit)
	defer cancel()
	return c.Connector.Connect(ctx)
}
