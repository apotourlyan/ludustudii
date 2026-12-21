package stream

import (
	"context"
	"sync"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	"github.com/apotourlyan/ludustudii/internal/kit/sse"
	"github.com/apotourlyan/ludustudii/internal/services/events/domain"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

// watchExpiry starts watching the expiry of session, whose stream reads
// sub, from expiresAt, its expiry as identity answered it, until ctx ends,
// as the request does (ADR 0065). It returns the function that stops the
// watcher and waits for it, so that nothing it started outlives the
// request.
func (h *Handler) watchExpiry(ctx context.Context, sub *pubsub.Subscription, session authn.Session, expiresAt time.Time) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	var watching sync.WaitGroup
	watching.Go(func() { h.watch(ctx, sub, session, expiresAt) })
	return func() {
		cancel()
		watching.Wait()
	}
}

// watch ends session's streams once it has expired, until ctx ends. It
// sets a timer for expiresAt, and asks identity again when it fires, with
// ctx: a session used meanwhile has a later expiry, for which it sets the
// timer again. A session that has expired ends its streams as its deletion
// does, with session.ended as their last event (endSession), not this
// stream's alone. The session's other streams watch its expiry too, and the
// first to find it expired ends them all.
//
// A failed answer is logged, and ends this stream alone, by closing sub,
// without session.ended: the session may still be active, and identity
// couldn't say. Its EventSource reconnects, and the new stream asks again as
// it opens, where a failure answers an error, from which the client backs
// off. That is the retry, without a second one here, and the stream
// doesn't carry the user's changes past an expiry it couldn't check.
//
// It ends a stream only by closing subscriptions, never the request, so
// the stream writes the events its subscription already holds before it
// ends, whichever way it does. Closing sub from here is safe:
// Subscription.Close may run in any goroutine, and Handle's own Close of it
// afterwards does nothing.
func (h *Handler) watch(ctx context.Context, sub *pubsub.Subscription, session authn.Session, expiresAt time.Time) {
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
			sub.Close()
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
