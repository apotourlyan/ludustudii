// Package extendsession implements recording a session's use, which
// extends its idle expiry. Routes that require a session run the handler's
// Handle after the authenticate handler's (see Service.ExtendSession),
// which leaves the use that is due to be recorded in the request's context
// (domain.WithSessionUse); public routes never run it (ADR 0060).
package extendsession

import (
	"context"
	"net/http"

	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

type store interface {
	TouchSession(ctx context.Context, p touchSessionParams) error
}

// Handler records the session use each request it handles carries.
type Handler struct {
	store store
}

// NewHandler returns a Handler that records session uses in s.
func NewHandler(s store) *Handler {
	return &Handler{store: s}
}

// Handle records the session use r's context carries
// (domain.PendingSessionUse), and returns r. A request without one,
// anonymous or with a session recorded recently, records nothing. A store
// error is returned as is, with a nil request. Handle never writes a
// response.
func (h *Handler) Handle(r *http.Request) (*http.Request, error) {
	ctx := r.Context()
	u, ok := domain.PendingSessionUse(ctx)
	if !ok {
		return r, nil
	}
	p := touchSessionParams{ID: u.ID, LastSeenAt: u.LastSeenAt, ExpiresAt: u.ExpiresAt}
	if err := h.store.TouchSession(ctx, p); err != nil {
		return nil, err
	}
	return r, nil
}
