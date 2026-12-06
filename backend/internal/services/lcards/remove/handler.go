// Package remove implements deleting a learning card.
package remove

import (
	"context"
	"net/http"
	"strings"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
)

type deleter interface {
	Delete(ctx context.Context, p deleteParams) error
}

// Handler serves the DELETE /api/library/cards/{id} endpoint.
type Handler struct {
	store           deleter
	validateParamID func(id string) error
}

// NewHandler returns a Handler that uses s for storage.
func NewHandler(s deleter) *Handler {
	return &Handler{
		store:           s,
		validateParamID: validateParamID,
	}
}

// Handle deletes the card whose ID is the {id} path parameter and responds 204,
// 400 for an invalid ID, or 404 for an ID the user that authn.UserID reports
// has no card with. Someone else's card is not found, exactly like one that
// doesn't exist (ADR 0055). The API rejects anonymous requests before Handle
// runs; the handler still checks UserID's ok as a safeguard, so the store never
// runs without an owner, and returns 401 unauthenticated without one.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()

	ownerID, ok := authn.UserID(ctx)
	if !ok {
		return httpkit.ErrUnauthenticated
	}

	id := strings.ToLower(r.PathValue("id"))
	if err := h.validateParamID(id); err != nil {
		return httpkit.Validation(err)
	}

	if err := h.store.Delete(ctx, deleteParams{ID: id, OwnerID: ownerID}); err != nil {
		return err
	}

	return httpkit.NoContent(w, http.StatusNoContent)
}

func validateParamID(id string) error {
	return validator.UUID7("id", id)
}
