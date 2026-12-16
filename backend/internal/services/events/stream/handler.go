// Package stream implements the event stream: the current user's changes,
// as server-sent events, for as long as the connection stays open.
package stream

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	"github.com/apotourlyan/ludustudii/internal/kit/sse"
)

type subscriber interface {
	Subscribe(key, group string) (*pubsub.Subscription, error)
}

// Handler serves the GET /api/events endpoint.
type Handler struct {
	broker subscriber
	opts   sse.Options
}

// NewHandler returns a Handler that streams the events b delivers, within
// b's limits on streams for the whole server and per user, paced by opts.
func NewHandler(b subscriber, opts sse.Options) *Handler {
	return &Handler{broker: b, opts: opts}
}

// Handle streams the events published for the user of the session that
// authn.CurrentSession reports, each as its publisher encoded it, through
// sse.Serve with the handler's options. The stream ends when the client
// leaves, the subscription closes (the stream fell behind, its session was
// deleted, or the server is shutting down) or a write fails. It subscribes in
// the session's group, so the session's deletion ends its streams alone.
//
// It subscribes first. Once the broker is closed, as the server shuts down,
// it answers an empty stream instead: 200, the reconnection delay, then the
// end, as sse.Serve writes a stream whose events are already closed. An
// EventSource gives up for good on any status but 200, so an error would
// leave the client without a stream, while an ended one reconnects, to the
// next instance. Any other failure to subscribe is returned for the router's
// error handler to report: 503 server_busy when the server already has as many
// streams open as its limit allows, checked first, then 429 too_many_streams
// when the user has as many as theirs allows (a HEAD holds a place while it
// runs), and the error otherwise. It returns what sse.Serve returns: the error
// when it can't clear the server's write deadline, before anything is written,
// and nil once the response is committed, however the stream ends (ADR 0050).
// It always closes its subscription, so nothing outlives the request. The API
// rejects anonymous requests before Handle runs; the handler still checks
// CurrentSession's ok as a safeguard, and returns 401 unauthenticated without
// one.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	session, ok := authn.CurrentSession(r.Context())
	if !ok {
		return httpkit.ErrUnauthenticated
	}

	sub, err := h.broker.Subscribe(session.UserID, session.ID)
	if errors.Is(err, pubsub.ErrClosed) {
		ended := make(chan []byte)
		close(ended)
		return sse.Serve(w, r, ended, h.opts)
	}
	if errors.Is(err, pubsub.ErrTotalLimit) {
		return httpkit.ErrServerBusy
	}
	if errors.Is(err, pubsub.ErrKeyLimit) {
		return httpkit.ErrTooManyStreams
	}
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	defer sub.Close()

	return sse.Serve(w, r, sub.Events(), h.opts)
}
