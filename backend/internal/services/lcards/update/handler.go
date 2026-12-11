// Package update implements replacing a learning card's content.
package update

import (
	"context"
	"net/http"
	"strings"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/sanitizer"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/domain"
)

type request struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type updater interface {
	Update(ctx context.Context, p updateParams) error
}

// Handler serves the PUT /api/library/cards/{id} endpoint.
type Handler struct {
	store           updater
	bind            func(r *http.Request, i any) error
	validate        func(req request) error
	validateParamID func(id string) error
}

// NewHandler returns a Handler that uses s for storage.
func NewHandler(s updater) *Handler {
	return &Handler{
		store:           s,
		bind:            bind,
		validate:        validate,
		validateParamID: validateParamID,
	}
}

// Handle sanitizes and validates the JSON title and description, replaces them
// on the card whose ID is the {id} path parameter and responds 204. Invalid
// input or an ID that is not a UUIDv7 (case-insensitive) gets 400 and an ID the
// user that authn.UserID reports has no card with gets 404. Someone else's card
// is not found, exactly like one that doesn't exist (ADR 0055). An oversized
// body (413) or an unsupported Content-Type (415) is returned for the router's
// error handler to report. The API rejects anonymous requests before Handle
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

	var req request
	if err := h.bind(r, &req); err != nil {
		return err
	}

	sanitize(&req)

	if err := h.validate(req); err != nil {
		return httpkit.Validation(err)
	}

	if err := h.store.Update(ctx, toParams(req, id, ownerID)); err != nil {
		return err
	}

	return httpkit.NoContent(w, http.StatusNoContent)
}

func bind(r *http.Request, i any) error {
	return httpkit.BindJSON(r, i)
}

func validate(req request) error {
	return validator.Validate(validator.DefaultMaxErrors, validator.All(
		validator.Field("title", req.Title, domain.ValidateTitle),
		validator.Field("description", req.Description, domain.ValidateDescription),
	))
}

func validateParamID(id string) error {
	return validator.UUID7("id", id)
}

func sanitize(req *request) {
	req.Title = sanitizer.String(req.Title)
	req.Description = sanitizer.String(req.Description)
}

func toParams(req request, id, ownerID string) updateParams {
	return updateParams{
		ID:          id,
		OwnerID:     ownerID,
		Title:       req.Title,
		Description: req.Description,
	}
}
