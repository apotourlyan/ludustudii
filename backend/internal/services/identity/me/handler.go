// Package me implements reading the current user: the user whose session
// the request carries.
package me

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

// Handler serves the GET /api/users/me endpoint.
type Handler struct {
	store store
}

// NewHandler returns a Handler that reads users from s.
func NewHandler(s store) *Handler {
	return &Handler{store: s}
}

// Handle responds 200 with the user that authn.UserID reports for the
// request. Until the API rejects anonymous requests to the routes that need
// a session, the handler rejects them itself: an anonymous request returns
// 401 unauthenticated without reading the store. So does a user deleted
// after the session was resolved, a race the API answers the same way.
// Store errors are returned for the router's error handler to report.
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
