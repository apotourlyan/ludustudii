package testkit

import (
	"context"
	"io"
	"net"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Proxy is a TCP proxy in front of the test database that a test can silence
// to stand in for a database that accepts a query and never answers (ADR
// 0076). pg_sleep can't: a database running it still answers a cancellation.
//
// It closes its connections when the test ends, which also ends what pgx
// leaves running, for up to 15 seconds, to close a connection whose query
// ran out of time.
type Proxy struct {
	listener net.Listener
	// network and address are the database's.
	network, address string
	silent           atomic.Bool
}

// ProxyConnectionString returns ConnectionString with the address of a Proxy
// in front of its database, and the proxy, for a test of how connections
// are opened. It needs a connection string in URL form.
func ProxyConnectionString(t *testing.T) (string, *Proxy) {
	t.Helper()
	connection := ConnectionString(t)
	config, err := pgx.ParseConfig(connection)
	if err != nil {
		t.Fatalf("parse %s: %v", dbConnectionStringKey, err)
	}
	u, err := url.Parse(connection)
	if err != nil {
		t.Fatalf("parse %s: not a URL", dbConnectionStringKey)
	}
	p := newProxy(t, config)
	u.Host = p.listener.Addr().String()
	return u.String(), p
}

// newProxy returns a proxy to the database config connects to, which closes
// when the test ends.
func newProxy(t *testing.T, config *pgx.ConnConfig) *Proxy {
	t.Helper()
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &Proxy{listener: listener}
	p.network, p.address = pgconn.NetworkAddress(config.Host, config.Port)

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	var serving sync.WaitGroup
	serving.Go(func() { p.serve(ctx) })
	t.Cleanup(func() {
		cancel()
		_ = listener.Close()
		serving.Wait()
	})
	return p
}

// Silence stops the proxy from answering. It still accepts connections and
// reads, but drops what it reads, from both sides, also on the connections
// already open.
func (p *Proxy) Silence() {
	p.silent.Store(true)
}

// Restore makes the proxy answer again. What it dropped is lost, so a
// connection that was waiting for an answer waits on, while a new one works.
func (p *Proxy) Restore() {
	p.silent.Store(false)
}

// dial connects to the proxy, whatever the address.
func (p *Proxy) dial(ctx context.Context, _, _ string) (net.Conn, error) {
	addr := p.listener.Addr()
	return new(net.Dialer).DialContext(ctx, addr.Network(), addr.String())
}

// serve forwards each connection it accepts until the listener closes, and
// returns once they have all closed, which ctx's end makes them do.
func (p *Proxy) serve(ctx context.Context) {
	var open sync.WaitGroup
	defer open.Wait()
	for {
		client, err := p.listener.Accept()
		if err != nil {
			return
		}
		open.Go(func() { p.forward(ctx, client) })
	}
}

// forward copies between client and a new connection to the database until
// either closes, and then closes both. ctx's end closes client.
func (p *Proxy) forward(ctx context.Context, client net.Conn) {
	defer client.Close()
	defer context.AfterFunc(ctx, func() { _ = client.Close() })()
	database, err := new(net.Dialer).DialContext(ctx, p.network, p.address)
	if err != nil {
		return
	}
	defer database.Close()

	var answers sync.WaitGroup
	answers.Go(func() {
		p.copy(client, database)
		_ = client.Close() // Ends the copy below.
	})
	p.copy(database, client)
	_ = database.Close() // Ends the copy above.
	answers.Wait()
}

// copy writes what it reads from from to to, or drops it while the proxy is
// silent, until either fails.
func (p *Proxy) copy(to io.Writer, from io.Reader) {
	buf := make([]byte, 32<<10)
	for {
		n, err := from.Read(buf)
		if err != nil {
			return
		}
		if p.silent.Load() {
			continue
		}
		if _, err := to.Write(buf[:n]); err != nil {
			return
		}
	}
}
