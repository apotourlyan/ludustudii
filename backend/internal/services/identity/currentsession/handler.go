// Package currentsession implements reading the current session: the
// session the request's cookie carries, with when it expires, when it ends
// and its user.
package currentsession

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

type userResponse struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type response struct {
	ID        string       `json:"id"`
	ExpiresAt time.Time    `json:"expires_at"`
	EndsAt    time.Time    `json:"ends_at"`
	User      userResponse `json:"user"`
}

type store interface {
	FindSession(ctx context.Context, p findSessionParams) (findSessionResult, error)
}

// Handler serves the GET /api/sessions/current endpoint.
type Handler struct {
	store  store
	policy domain.SessionPolicy
	now    func() time.Time
}

// NewHandler returns a Handler that finds sessions in s, and tells when they
// end by p, on the system clock.
func NewHandler(s store, p domain.SessionPolicy) *Handler {
	return &Handler{
		store:  s,
		policy: p,
		now:    time.Now,
	}
}

// Handle responds 200 with the unexpired session whose token the request's
// session cookie carries, with its user. It runs after the authenticate
// handler, which may have just recorded this use, so the expiry it reads is
// the extended one. The API rejects requests without a session before
// Handle runs; the handler still returns 401 unauthenticated without a token
// in the cookie, or for a session the store doesn't find, such as one
// deleted or expired since the authenticate handler ran, as if the session
// were gone. Store errors are returned for the router's error handler to
// report.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	tok, ok := domain.SessionToken(r)
	if !ok {
		return httpkit.ErrUnauthenticated
	}

	s, err := h.store.FindSession(r.Context(), findSessionParams{TokenHash: tok.Hash, Now: h.now()})
	if errors.Is(err, kit.ErrNotFound) {
		return httpkit.ErrUnauthenticated
	}
	if err != nil {
		return err
	}

	return httpkit.JSON(w, http.StatusOK, h.toResp(s))
}

// toResp returns the session with its user, with its expiry and its end, by
// the policy from its stored creation, in UTC, which JSON encodes as RFC
// 3339.
func (h *Handler) toResp(s findSessionResult) response {
	return response{
		ID:        s.ID,
		ExpiresAt: s.ExpiresAt.UTC(),
		EndsAt:    h.policy.EndsAt(s.CreatedAt).UTC(),
		User:      userResponse{ID: s.UserID, Email: s.UserEmail},
	}
}
