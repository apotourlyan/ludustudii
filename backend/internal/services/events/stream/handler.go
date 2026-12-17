// Package stream implements the event stream: the current user's changes,
// as server-sent events, for as long as the connection stays open.
package stream

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	"github.com/apotourlyan/ludustudii/internal/kit/sse"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

type subscriber interface {
	Subscribe(key, group string) (*pubsub.Subscription, error)
}

// Handler serves the GET /api/events endpoint.
type Handler struct {
	broker          subscriber
	asker           dispatch.Asker
	opts            sse.Options
	isSessionActive func(ctx context.Context, a dispatch.Asker, q contract.IsSessionActive) (contract.IsSessionActiveAnswer, error)
}

// NewHandler returns a Handler that streams the events b delivers, within
// b's limits on streams for the whole server and per user, paced by opts,
// asking identity through a whether a stream's session is active.
func NewHandler(b subscriber, a dispatch.Asker, opts sse.Options) *Handler {
	return &Handler{
		broker:          b,
		asker:           a,
		opts:            opts,
		isSessionActive: isSessionActive,
	}
}

// Handle streams the events published for the user of the session that
// authn.CurrentSession reports, each as its publisher encoded it, through
// sse.Serve with the handler's options. The stream ends when the client
// leaves, the subscription closes (the stream fell behind, its session was
// deleted, or the server is shutting down) or a write fails. It subscribes in
// the session's group, so the session's deletion ends its streams alone.
//
// It subscribes first. Once the broker is closed, as the server shuts down,
// it answers with sse.Reconnect instead: 200, the reconnection delay, then
// the end. An EventSource gives up for good on any status but 200, so an
// error would leave the client without a stream, while an ended one
// reconnects, to the next instance. Any other failure to subscribe is
// returned for the router's error handler to report: 503 server_busy when
// the server already has as many streams open as its limit allows, checked
// first, then 429 too_many_streams when the user has as many as theirs
// allows (a HEAD holds a place while it runs), and the error otherwise.
//
// Once it has subscribed, it asks identity whether the session is active
// (contract.IsSessionActive, ADR 0065). When it isn't, it returns 401
// unauthenticated, and when asking fails, the error; otherwise it returns
// what sse.Serve returns: the error when it can't clear the server's write
// deadline, before anything is written, and nil once the response is
// committed, however the stream ends (ADR 0050). It always closes its
// subscription, so nothing outlives the request. The API rejects anonymous
// requests before Handle runs; the handler still checks CurrentSession's ok
// as a safeguard, and returns 401 unauthenticated without one.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	current, ok := authn.CurrentSession(r.Context())
	if !ok {
		return httpkit.ErrUnauthenticated
	}

	sub, err := h.broker.Subscribe(current.UserID, current.ID)
	if errors.Is(err, pubsub.ErrClosed) {
		// An error would make EventSource give up; this reconnects it.
		return sse.Reconnect(w, r, h.opts)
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

	session, err := h.isSessionActive(r.Context(), h.asker,
		contract.IsSessionActive{UserID: current.UserID, SessionID: current.ID})
	if err != nil {
		return fmt.Errorf("ask whether the session is active: %w", err)
	}
	if !session.IsActive {
		return httpkit.ErrUnauthenticated
	}

	return sse.Serve(w, r, sub.Events(), h.opts)
}

func isSessionActive(ctx context.Context, a dispatch.Asker, q contract.IsSessionActive) (contract.IsSessionActiveAnswer, error) {
	return dispatch.Ask[contract.IsSessionActive, contract.IsSessionActiveAnswer](ctx, a, q)
}
