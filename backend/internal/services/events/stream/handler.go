// Package stream implements the event stream: the current user's changes,
// as server-sent events, for as long as the connection stays open.
package stream

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	"github.com/apotourlyan/ludustudii/internal/kit/sse"
)

type subscriber interface {
	Subscribe(key, group string, l pubsub.Limits) (*pubsub.Subscription, error)
}

// Timing is how a stream paces its writes.
type Timing struct {
	// WriteTimeout is how long each write may take.
	WriteTimeout time.Duration
	// HeartbeatInterval is how long the stream stays silent before it
	// writes a comment.
	HeartbeatInterval time.Duration
	// RetryDelay is the reconnection delay the stream starts with.
	RetryDelay time.Duration
}

// Handler serves the GET /api/events endpoint.
type Handler struct {
	broker subscriber
	limits pubsub.Limits
	timing Timing
}

// NewHandler returns a Handler that streams the events b delivers, up to
// l.Total streams at once for the whole server and l.PerKey per user,
// paced by t.
func NewHandler(b subscriber, l pubsub.Limits, t Timing) *Handler {
	return &Handler{broker: b, limits: l, timing: t}
}

// Handle streams the events published for the user of the session that
// authn.CurrentSession reports, each as its publisher encoded it, until the
// request's context ends (the client left), the subscription closes (the
// stream fell behind, its session was deleted, or the server is shutting
// down) or a write fails. It subscribes in the session's group, so the
// session's deletion ends its streams alone.
//
// It subscribes first, so a failure to subscribe is returned for the router's
// error handler to report: 503 server_busy when the server already has as many
// streams open as its limit allows, checked first, then 429 too_many_streams
// when the user has as many as theirs allows (a HEAD holds a place while it
// runs), and the error otherwise. It then clears the server's write deadline,
// which counts from the start of the request and would end the stream, and
// answers 200 as text/event-stream, with X-Accel-Buffering: no so that proxies
// pass each event on at once. It writes the reconnection delay and flushes, so
// the headers go out at once, and a HEAD ends there. After that, it writes each
// event as it arrives, or a comment when the stream has been silent for the
// heartbeat interval. Every write gets the write timeout from when it starts,
// and is flushed.
//
// Once the response is committed, Handle returns nil however the stream
// ends: there's no response left to change, and a client that leaves isn't
// an error (ADR 0050). It always closes its subscription, so nothing
// outlives the request. The API rejects anonymous requests before Handle
// runs; the handler still checks CurrentSession's ok as a safeguard, and
// returns 401 unauthenticated without one.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()

	session, ok := authn.CurrentSession(ctx)
	if !ok {
		return httpkit.ErrUnauthenticated
	}

	sub, err := h.broker.Subscribe(session.UserID, session.ID, h.limits)
	if errors.Is(err, pubsub.ErrTotalLimit) {
		return httpkit.ErrServerBusy
	}
	if errors.Is(err, pubsub.ErrLimit) {
		return httpkit.ErrTooManyStreams
	}
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	defer sub.Close()

	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Time{}); err != nil {
		return fmt.Errorf("clear write deadline: %w", err)
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	if err := h.send(ctx, w, rc, func(w io.Writer) error {
		return sse.WriteRetry(w, h.timing.RetryDelay)
	}); err != nil || r.Method == http.MethodHead {
		return nil
	}

	idle := time.NewTimer(h.timing.HeartbeatInterval)
	defer idle.Stop()
	for {
		var write func(io.Writer) error
		select {
		case <-ctx.Done():
			return nil
		case event, ok := <-sub.Events():
			if !ok {
				return nil
			}
			write = func(w io.Writer) error {
				_, err := w.Write(event)
				return err
			}
		case <-idle.C:
			write = func(w io.Writer) error {
				return sse.WriteComment(w, "heartbeat")
			}
		}
		if err := h.send(ctx, w, rc, write); err != nil {
			return nil
		}
		idle.Reset(h.timing.HeartbeatInterval)
	}
}

// send runs write on w within the write timeout from now, and flushes it.
// A failure ends the stream, so it's logged at debug, with the reason, and
// returned.
func (h *Handler) send(ctx context.Context, w io.Writer, rc *http.ResponseController, write func(io.Writer) error) error {
	err := rc.SetWriteDeadline(time.Now().Add(h.timing.WriteTimeout))
	if err == nil {
		err = write(w)
	}
	if err == nil {
		err = rc.Flush()
	}
	if err != nil {
		slog.DebugContext(ctx, "Event stream write failed", "error", err)
	}
	return err
}
