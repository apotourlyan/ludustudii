// Package create implements creating a learning card.
package create

import (
	"context"
	"log/slog"
	"net/http"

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

type response struct {
	ID string `json:"id"`
}

type creator interface {
	Create(ctx context.Context, p createParams) (createResult, error)
}

type publisher interface {
	Publish(userID string, event []byte)
}

// Handler serves the POST /api/library/cards endpoint.
type Handler struct {
	store    creator
	events   publisher
	bind     func(r *http.Request, i any) error
	validate func(req request) error
	encode   func(e domain.Event) ([]byte, error)
}

// NewHandler returns a Handler that uses s for storage and publishes each
// card it creates to p.
func NewHandler(s creator, p publisher) *Handler {
	return &Handler{
		store:    s,
		events:   p,
		bind:     bind,
		validate: validate,
		encode:   domain.EncodeEvent,
	}
}

// Handle sanitizes and validates the JSON title and description, inserts the
// card, owned by the user that authn.UserID reports (ADR 0055), publishes its
// card.created event to the owner's event streams (ADR 0065), and responds
// 201 with its ID in the body and its URL in the Location header. The event
// is published once the store has returned, so only a stored card is, and a
// failure to encode it is logged without failing the request: the card is
// stored, and a stream that misses the event recovers when it reconnects.
// Invalid input
// gets 400. An oversized body (413) or an unsupported Content-Type (415) is
// returned for the router's error handler to report. The API rejects anonymous
// requests before Handle runs; the handler still checks UserID's ok as a
// safeguard, so the store never runs without an owner, and returns 401
// unauthenticated without one.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()

	ownerID, ok := authn.UserID(ctx)
	if !ok {
		return httpkit.ErrUnauthenticated
	}

	var req request
	if err := h.bind(r, &req); err != nil {
		return err
	}

	sanitize(&req)

	if err := h.validate(req); err != nil {
		return httpkit.Validation(err)
	}

	data, err := h.store.Create(ctx, toParams(req, ownerID))
	if err != nil {
		return err
	}

	if event, err := h.encode(toEvent(data)); err != nil {
		slog.ErrorContext(ctx, "Failed to encode a card event", "event", domain.EventCardCreated, "error", err)
	} else {
		h.events.Publish(ownerID, event)
	}

	w.Header().Set("Location", domain.CardsPath+"/"+data.ID)
	return httpkit.JSON(w, http.StatusCreated, toResp(data))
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

func sanitize(req *request) {
	req.Title = sanitizer.String(req.Title)
	req.Description = sanitizer.String(req.Description)
}

func toParams(req request, ownerID string) createParams {
	return createParams{
		OwnerID:     ownerID,
		Title:       req.Title,
		Description: req.Description,
	}
}

func toResp(data createResult) response {
	return response{ID: data.ID}
}

func toEvent(data createResult) domain.CardCreatedEventData {
	return domain.CardCreatedEventData(data)
}
