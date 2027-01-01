// Package stream implements the event stream: the current user's changes,
// as server-sent events, for as long as the connection stays open.
package stream

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	"github.com/apotourlyan/ludustudii/internal/kit/sse"
	"github.com/apotourlyan/ludustudii/internal/services/events/domain"
	identity "github.com/apotourlyan/ludustudii/internal/services/identity/contract"
	lcards "github.com/apotourlyan/ludustudii/internal/services/lcards/contract"
)

type broker interface {
	Subscribe(key, group string) (*pubsub.Subscription, error)
	Publish(key string, event []byte)
}

// Handler serves the GET /api/events endpoint.
type Handler struct {
	broker          broker
	cfg             sse.Config
	isSessionActive func(ctx context.Context, q identity.IsSessionActive) (identity.IsSessionActiveAnswer, error)
	latestChange    func(ctx context.Context, q lcards.LatestChange) (lcards.LatestChangeAnswer, error)
	endSession      func(userID, sessionID string)
	log             *slog.Logger
}

// NewHandler returns a Handler that streams the events b delivers, within
// b's limits on streams for the whole server and per user, paced by cfg,
// asking identity with isSessionActive whether a stream's session is
// active, and when it expires, and lcards with latestChange for the number it
// publishes to b when a stream opens, and ending an expired session's streams
// with endSession, which sends each of them session.ended as its last event. It
// logs to log what its expiry timer can't return.
func NewHandler(
	log *slog.Logger,
	b broker,
	isSessionActive func(ctx context.Context, q identity.IsSessionActive) (identity.IsSessionActiveAnswer, error),
	latestChange func(ctx context.Context, q lcards.LatestChange) (lcards.LatestChangeAnswer, error),
	endSession func(userID, sessionID string),
	cfg sse.Config,
) *Handler {
	return &Handler{
		broker:          b,
		cfg:             cfg,
		isSessionActive: isSessionActive,
		latestChange:    latestChange,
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
// (identity.IsSessionActive, ADR 0065). When it isn't, it returns 401
// unauthenticated, and when asking fails, the error: wrapping context.Canceled
// when the client leaves while it asks, which the error handler takes for the
// client leaving (ADR 0050). Then it asks lcards for the number of the latest
// change to the user's cards (lcards.LatestChange), and publishes it to the
// user's streams as card.latest_change, so the client can tell whether it
// missed any (ADR 0080). This stream gets it, and any change committed after
// the answer, since it has already subscribed. The user's other streams get it
// too, which is harmless: the number is the user's. It may come before or after
// any change's event, and nothing may rely on which: it only says whether a
// client is behind. When asking fails, it returns the error, as for the
// session, and the stream doesn't open. Then it clears the request's time limit
// (httpkit.ClearTimeout, ADR 0079), which covers opening the stream, login
// check included, and which the stream has to outlive. It returns the error
// when time has already run out. Otherwise it returns what sse.Serve returns:
// the error when it can't clear the server's write deadline, before anything is
// written, and nil once the response is committed, however the stream ends (ADR
// 0050). While it streams, it watches the session's expiry, from the answer
// (watchExpiry, in expiry.go), which ends the stream only by closing
// subscriptions, so the stream writes what its subscription holds first. It
// always stops watching, and then closes its subscription, before it returns,
// so nothing outlives the request. The API rejects anonymous requests before
// Handle runs; the handler still checks CurrentSession's ok as a safeguard, and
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

	answer, err := h.isSessionActive(r.Context(),
		identity.IsSessionActive{UserID: session.UserID, SessionID: session.ID})
	if err != nil {
		return fmt.Errorf("ask whether the session is active: %w", err)
	}
	if !answer.IsActive {
		return httpkit.ErrUnauthenticated
	}
	if err := h.publishLatestChange(r.Context(), session.UserID); err != nil {
		return err
	}
	if err := httpkit.ClearTimeout(r.Context()); err != nil {
		return fmt.Errorf("open the stream: %w", err)
	}

	stopWatching := h.watchExpiry(r.Context(), sub, session, answer.ExpiresAt)
	defer stopWatching()

	return sse.Serve(w, r, sub.Events(), h.cfg)
}

// publishLatestChange publishes card.latest_change to userID's streams, with
// the number lcards answers.
func (h *Handler) publishLatestChange(ctx context.Context, userID string) error {
	latest, err := h.latestChange(ctx, lcards.LatestChange{OwnerID: userID})
	if err != nil {
		return fmt.Errorf("ask for the latest change: %w", err)
	}
	event, err := sse.EncodeJSON(domain.CardLatestChangeEventName,
		domain.CardLatestChangeEvent{ChangeNumber: latest.ChangeNumber})
	if err != nil {
		return fmt.Errorf("encode %s: %w", domain.CardLatestChangeEventName, err)
	}
	h.broker.Publish(userID, event)
	return nil
}
