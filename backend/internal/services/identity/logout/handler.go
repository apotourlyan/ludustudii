// Package logout implements logging out: ending the session the request
// carries.
package logout

import (
	"context"
	"net/http"

	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

type store interface {
	DeleteSession(ctx context.Context, tokenHash []byte) (*deleteSessionResult, error)
}

type publisher interface {
	Publish(ctx context.Context, event dispatch.Keyed)
}

// Handler serves the DELETE /api/sessions/current endpoint.
type Handler struct {
	store  store
	events publisher
}

// NewHandler returns a Handler that deletes sessions from s, and publishes
// each one it deletes to events.
func NewHandler(s store, events publisher) *Handler {
	return &Handler{store: s, events: events}
}

// Handle logs out. If the request's session cookie holds a token, it
// deletes that token's session, whether or not the session is still valid,
// so it also ends one that authentication treated as expired; a session
// that doesn't exist isn't an error. It publishes a session it deleted as a
// contract.SessionDeleted, which ends the session's event streams (ADR
// 0065), after the deletion, so no stream ends for a session that's still
// there; a subscriber can't fail the logout (ADR 0066). It then expires the
// session cookie and responds 204, with or without a session.
//
// The deletion comes first: a store error is returned as is, for the
// pipeline's error handler to report, before any header is set. A failed
// logout thus leaves the cookie alone, and the client keeps the token to
// retry with. Expiring the cookie first would leave a session the client
// can no longer end, though it stays valid on the server, which defeats
// logging out when the token has leaked.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	if carried, ok := domain.SessionToken(r); ok {
		deleted, err := h.store.DeleteSession(r.Context(), carried.Hash)
		if err != nil {
			return err
		}
		if deleted != nil {
			h.events.Publish(r.Context(), toEvent(*deleted))
		}
	}

	http.SetCookie(w, domain.ExpiredSessionCookie())
	return httpkit.NoContent(w, http.StatusNoContent)
}

func toEvent(data deleteSessionResult) contract.SessionDeleted {
	return contract.SessionDeleted{UserID: data.UserID, SessionID: data.SessionID}
}
