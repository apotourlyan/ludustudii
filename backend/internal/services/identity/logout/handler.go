// Package logout implements logging out: ending the session the request
// carries.
package logout

import (
	"context"
	"net/http"

	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

type store interface {
	DeleteSession(ctx context.Context, tokenHash []byte) error
}

// Handler serves the DELETE /api/sessions/current endpoint.
type Handler struct {
	store store
}

// NewHandler returns a Handler that deletes sessions from s.
func NewHandler(s store) *Handler {
	return &Handler{store: s}
}

// Handle logs out. If the request's session cookie holds a token, it
// deletes that token's session, whether or not the session is still valid,
// so it also ends one that authentication treated as expired; a session
// that doesn't exist isn't an error. It then expires the session cookie and
// responds 204, with or without a session.
//
// The deletion comes first: a store error is returned as is, for the
// router's error handler to report, before any header is set. A failed
// logout thus leaves the cookie alone, and the client keeps the token to
// retry with. Expiring the cookie first would leave a session the client
// can no longer end, though it stays valid on the server, which defeats
// logging out when the token has leaked.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	if carried, ok := domain.SessionToken(r); ok {
		if err := h.store.DeleteSession(r.Context(), carried.Hash); err != nil {
			return err
		}
	}

	http.SetCookie(w, domain.ExpiredSessionCookie())
	return httpkit.NoContent(w, http.StatusNoContent)
}
