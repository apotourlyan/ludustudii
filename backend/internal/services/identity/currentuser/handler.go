// Package currentuser implements reading the current user: the user whose
// session the request carries.
package currentuser

import (
	"context"
	"errors"
	"net/http"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
)

type response struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type store interface {
	GetUser(ctx context.Context, id string) (getUserResult, error)
}

// Handler serves the GET /api/users/current endpoint.
type Handler struct {
	store store
}

// NewHandler returns a Handler that reads users from s.
func NewHandler(s store) *Handler {
	return &Handler{store: s}
}

// Handle responds 200 with the user that authn.UserID reports for the
// request. The API rejects anonymous requests before Handle runs; the
// handler still checks UserID's ok as a safeguard, so it never reads the
// store with an empty ID, and returns 401 unauthenticated without one. A
// user deleted after the session was resolved also gets 401
// unauthenticated, as if the session were gone.
// Store errors are returned for the pipeline's error handler to report.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()

	id, ok := authn.UserID(ctx)
	if !ok {
		return httpkit.ErrUnauthenticated
	}

	u, err := h.store.GetUser(ctx, id)
	if errors.Is(err, kit.ErrNotFound) {
		return httpkit.ErrUnauthenticated
	}
	if err != nil {
		return err
	}

	return httpkit.JSON(w, http.StatusOK, toResp(u))
}

func toResp(u getUserResult) response {
	return response(u)
}
