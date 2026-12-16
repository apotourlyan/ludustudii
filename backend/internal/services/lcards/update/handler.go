// Package update implements replacing a learning card's content.
package update

import (
	"context"
	"log/slog"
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
	Update(ctx context.Context, p updateParams) (updateResult, error)
}

type publisher interface {
	Publish(userID string, event []byte)
}

// Handler serves the PUT /api/library/cards/{id} endpoint.
type Handler struct {
	store           updater
	events          publisher
	bind            func(r *http.Request, i any) error
	validate        func(req request) error
	validateParamID func(id string) error
	encode          func(e domain.Event) ([]byte, error)
}

// NewHandler returns a Handler that uses s for storage and publishes each
// card it updates to p.
func NewHandler(s updater, p publisher) *Handler {
	return &Handler{
		store:           s,
		events:          p,
		bind:            bind,
		validate:        validate,
		validateParamID: validateParamID,
		encode:          domain.EncodeEvent,
	}
}

// Handle sanitizes and validates the JSON title and description, replaces them
// on the card whose ID is the {id} path parameter, publishes the card as the
// update left it, in its card.updated event, to the owner's event streams
// (ADR 0065), and responds 204. The event is published once the store has
// returned, and only for a card it updated; a failure to encode it is logged
// without failing the request. Invalid input or an ID that is not a UUIDv7
// (case-insensitive) gets 400 and an ID the user that authn.UserID reports
// has no card with gets 404. Someone else's card is not found, exactly like
// one that doesn't exist (ADR 0055). An oversized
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

	data, err := h.store.Update(ctx, toParams(req, id, ownerID))
	if err != nil {
		return err
	}

	if event, err := h.encode(toEvent(data)); err != nil {
		slog.ErrorContext(ctx, "Failed to encode a card event", "event", domain.EventCardUpdated, "error", err)
	} else {
		h.events.Publish(ownerID, event)
	}

	return httpkit.NoContent(w, http.StatusNoContent)
}

func bind(r *http.Request, i any) error {
	return httpkit.BindJSON(r, i)
}

func validate(req request) error {
	return validator.Validate(
		validator.Field("title", req.Title, domain.ValidateTitle),
		validator.Field("description", req.Description, domain.ValidateDescription),
	)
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

func toEvent(data updateResult) domain.CardUpdatedEventData {
	return domain.CardUpdatedEventData(data)
}
