// Package stream implements the event stream: the current user's changes,
// as server-sent events, for as long as the connection stays open.
package stream

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	"github.com/apotourlyan/ludustudii/internal/kit/sse"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

type broker interface {
	Subscribe(key, group string) (*pubsub.Subscription, error)
}

// Handler serves the GET /api/events endpoint.
type Handler struct {
	broker          broker
	cfg             sse.Config
	isSessionActive func(ctx context.Context, q contract.IsSessionActive) (contract.IsSessionActiveAnswer, error)
	endSession      func(userID, sessionID string)
	log             *slog.Logger
}

// NewHandler returns a Handler that streams the events b delivers, within
// b's limits on streams for the whole server and per user, paced by cfg,
// asking identity with isSessionActive whether a stream's session is
// active, and when it expires, and ending an expired session's streams with
// endSession, which sends each of them session.ended as its last event. It
// logs to log what its expiry timer can't return.
func NewHandler(
	log *slog.Logger,
	b broker,
	isSessionActive func(ctx context.Context, q contract.IsSessionActive) (contract.IsSessionActiveAnswer, error),
	endSession func(userID, sessionID string),
	cfg sse.Config,
) *Handler {
	return &Handler{
		broker:          b,
		cfg:             cfg,
		isSessionActive: isSessionActive,
		endSession:      endSession,
		log:             log,
	}
}

// Handle streams the events published for the user of the session that
// authn.CurrentSession reports, each as its publisher encoded it, through
// sse.Serve with the handler's configuration. The stream ends when the client
// leaves, the subscription closes (the stream fell behind, its session was
// deleted or expired, its expiry couldn't be checked, or the server is
// shutting down) or a write fails. It subscribes in the session's group,
// so the session's deletion ends its streams alone.
//
// It subscribes first. Once the broker is closed, as the server shuts down,
// it answers with sse.Reconnect instead: 200, the reconnection delay, the
// heartbeat, then the end. An EventSource gives up for good on any status
// but 200, so an error would leave the client without a stream, while an
// ended one reconnects, to the next instance. Any other failure to subscribe is
// returned for the pipeline's error handler to report: 503 server_busy when
// the server already has as many streams open as its limit allows, checked
// first, then 429 too_many_streams when the user has as many as theirs
// allows (a HEAD holds a place while it runs), and the error otherwise.
//
// Once it has subscribed, it asks identity whether the session is active
// (contract.IsSessionActive, ADR 0065), and then gives the response
// cfg.WriteTimeout from now, whatever the answer, so that a slow one can
// still be reported (ADR 0077). It returns the error when it can't, joined
// with the question's. When the session isn't active, it returns 401
// unauthenticated, and when asking fails, the error: wrapping
// context.Canceled when the client leaves while it asks, which the error
// handler takes for the client leaving (ADR 0050). Otherwise it returns
// what sse.Serve returns: the error when it can't clear the server's write
// deadline, before anything is written, and nil once the response is
// committed, however the stream ends (ADR 0050). While it streams, it
// watches the session's expiry, from the answer (watchExpiry, in
// expiry.go), which ends the stream only by closing subscriptions, so the
// stream writes what its subscription holds first. It always stops
// watching, and then closes its subscription, before it returns, so nothing
// outlives the request. The API rejects anonymous requests before Handle
// runs; the handler still checks CurrentSession's ok as a safeguard, and
// returns 401 unauthenticated without one.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	session, ok := authn.CurrentSession(r.Context())
	if !ok {
		return httpkit.ErrUnauthenticated
	}

	sub, err := h.broker.Subscribe(session.UserID, session.ID)
	if errors.Is(err, pubsub.ErrClosed) {
		// An error would make EventSource give up; this reconnects it.
		return sse.Reconnect(w, r, h.cfg)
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

	answer, askErr := h.isSessionActive(r.Context(),
		contract.IsSessionActive{UserID: session.UserID, SessionID: session.ID})
	// The server's write deadline counts from the start of the request, and
	// may have passed during the two session lookups, the login check and
	// this one, which would lose the answer.
	err = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(h.cfg.WriteTimeout))
	if err != nil {
		return fmt.Errorf("set write deadline: %w", errors.Join(err, askErr))
	}
	if askErr != nil {
		return fmt.Errorf("ask whether the session is active: %w", askErr)
	}
	if !answer.IsActive {
		return httpkit.ErrUnauthenticated
	}

	stopWatching := h.watchExpiry(r.Context(), sub, session, answer.ExpiresAt)
	defer stopWatching()

	return sse.Serve(w, r, sub.Events(), h.cfg)
}
