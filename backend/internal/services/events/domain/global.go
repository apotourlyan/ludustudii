// Package domain holds the constants of the event stream (ADR 0065).
package domain

import "time"

// EventsPath is the URL path of the event stream.
const EventsPath = "/api/events"

// How a stream is paced. They aren't configuration: the service's routes
// give them to the stream handler, whose unit tests set their own.
const (
	// HeartbeatInterval is how long a stream stays silent before it sends
	// a comment, so proxies, which commonly drop a connection idle for 30
	// to 60 seconds, keep it open.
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
