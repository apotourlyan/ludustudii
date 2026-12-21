// Package stream implements the event stream: the current user's changes,
// as server-sent events, for as long as the connection stays open.
package stream

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	"github.com/apotourlyan/ludustudii/internal/kit/sse"
	"github.com/apotourlyan/ludustudii/internal/services/events/domain"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

type broker interface {
	Subscribe(key, group string) (*pubsub.Subscription, error)
	CloseGroup(key, group string)
	EndGroup(key, group string, final []byte)
}

// Handler serves the GET /api/events endpoint.
type Handler struct {
	broker          broker
	opts            sse.Options
	isSessionActive func(ctx context.Context, q contract.IsSessionActive) (contract.IsSessionActiveAnswer, error)
	log             *slog.Logger
}

// NewHandler returns a Handler that streams the events b delivers, within
// b's limits on streams for the whole server and per user, paced by opts,
// asking identity with isSessionActive whether a stream's session is
// active, and when it expires. It logs to log what its expiry timer can't
// return.
func NewHandler(
	log *slog.Logger,
	b broker,
	isSessionActive func(ctx context.Context, q contract.IsSessionActive) (contract.IsSessionActiveAnswer, error),
	opts sse.Options,
) *Handler {
	return &Handler{
		broker:          b,
		opts:            opts,
		isSessionActive: isSessionActive,
		log:             log,
	}
}

// Handle streams the events published for the user of the session that
// authn.CurrentSession reports, each as its publisher encoded it, through
// sse.Serve with the handler's options. The stream ends when the client
// leaves, the subscription closes (the stream fell behind, its session was
// deleted or expired, or the server is shutting down) or a write fails. It
// subscribes in the session's group, so the session's deletion ends its
// streams alone.
//
// It subscribes first. Once the broker is closed, as the server shuts down,
// it answers with sse.Reconnect instead: 200, the reconnection delay, the
// heartbeat, then the end. An EventSource gives up for good on any status
// but 200, so an error would leave the client without a stream, while an
// ended one reconnects, to the next instance. Any other failure to subscribe is
// returned for the router's error handler to report: 503 server_busy when
// the server already has as many streams open as its limit allows, checked
// first, then 429 too_many_streams when the user has as many as theirs
// allows (a HEAD holds a place while it runs), and the error otherwise.
//
// Once it has subscribed, it asks identity whether the session is active
// (contract.IsSessionActive, ADR 0065). When it isn't, it returns 401
// unauthenticated, and when asking fails, the error: wrapping
// context.Canceled when the client leaves while it asks, which the error
// handler takes for the client leaving (ADR 0050). Otherwise it returns
// what sse.Serve returns: the error when it can't clear the server's write
// deadline, before anything is written, and nil once the response is
// committed, however the stream ends (ADR 0050). While it streams, it
// watches the session's expiry, from the answer (watchExpiry). It always
// stops watching and closes its subscription before it returns, so nothing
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

	answer, err := h.isSessionActive(r.Context(),
		contract.IsSessionActive{UserID: session.UserID, SessionID: session.ID})
	if err != nil {
		return fmt.Errorf("ask whether the session is active: %w", err)
	}
	if !answer.IsActive {
		return httpkit.ErrUnauthenticated
	}

	ctx, endStream := context.WithCancel(r.Context())
	var watching sync.WaitGroup
	defer func() {
		endStream()
		watching.Wait()
	}()
	watching.Go(func() { h.watchExpiry(ctx, endStream, session, answer.ExpiresAt) })

	return sse.Serve(w, r.WithContext(ctx), sub.Events(), h.opts)
}

// watchExpiry ends session's streams once it has expired, until ctx ends,
// as the request does, or it ends them itself (ADR 0065). It sets a timer
// for expiresAt, the session's expiry as identity answered it, and asks
// identity again when it fires, with ctx: a session used meanwhile has a
// later expiry, for which it sets the timer again. A session that has
// expired ends its streams as its deletion does, with session.ended as
// their last event (endSession), not this stream's alone. The session's
// other streams watch its expiry too, and the first to find it expired ends
// them all.
//
// A failed answer is logged, and ends this stream alone, with endStream,
// without session.ended: the session may still be active, and identity
// couldn't say. Its EventSource reconnects, and the new stream asks again as
// it opens, where a failure answers an error, from which the client backs
// off. That is the retry, without a second one here, and the stream
// doesn't carry the user's changes past an expiry it couldn't check.
func (h *Handler) watchExpiry(ctx context.Context, endStream context.CancelFunc, session authn.Session, expiresAt time.Time) {
	q := contract.IsSessionActive{UserID: session.UserID, SessionID: session.ID}
	timer := time.NewTimer(time.Until(expiresAt))
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		answer, err := h.isSessionActive(ctx, q)
		if ctx.Err() != nil {
			// The request ended while it asked: there's no stream to end.
			return
		}
		if err != nil {
			h.log.ErrorContext(ctx, "Failed to check an event stream's session expiry", "error", err)
			endStream()
			return
		}
		if !answer.IsActive {
			h.endSession(ctx, session)
			return
		}
		timer.Reset(time.Until(answer.ExpiresAt))
	}
}

// endSession ends session's streams with session.ended as their last
// event. When it can't encode the event, which it logs, it ends them
// without it.
func (h *Handler) endSession(ctx context.Context, session authn.Session) {
	ended, err := sse.EncodeJSON(domain.SessionEndedEventName, domain.SessionEndedEvent{})
	if err != nil {
		h.log.ErrorContext(ctx, "Failed to encode session.ended", "error", err)
		h.broker.CloseGroup(session.UserID, session.ID)
		return
	}
	h.broker.EndGroup(session.UserID, session.ID, ended)
}
