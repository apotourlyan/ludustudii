// Package domain holds the constants of the event stream and the data of
// its events, as the spec describes them (ADR 0065).
package domain

import "time"

// EventsPath is the URL path of the event stream.
const EventsPath = "/api/events"

// How a stream is paced. They aren't configuration: the service's routes
// give them to the stream handler, whose unit tests set their own.
const (
	// WriteTimeout is how long one write to a stream may wait for the
	// client to take it, which a live client never makes a small event
	// do: a write waits only once the connection's send buffer is full.
	WriteTimeout = 10 * time.Second
	// HeartbeatInterval is how long a stream stays silent before it sends
	// its heartbeat, an event carrying this interval, so proxies, which
	// commonly drop a connection idle for 30 to 60 seconds, keep it open,
	// and the client, which takes the interval from it, can tell a quiet
	// stream from a dead one.
	HeartbeatInterval = 25 * time.Second
	// RetryDelay is how long EventSource waits before it reconnects a
	// stream that ended.
	RetryDelay = 3 * time.Second
)

// StreamBuffer is how many events a stream holds while it writes others. A
// stream that falls further behind is closed (see pubsub.Broker.Publish),
// and its client reconnects. The events service builds its broker with
// it.
const StreamBuffer = 64
