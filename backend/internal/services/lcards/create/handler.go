// Package create implements creating a learning card.
package create

import (
	"context"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/sanitizer"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/contract"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/domain"
)

type request struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type response struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	ChangeNumber int64     `json:"change_number"`
}

type creator interface {
	Create(ctx context.Context, p createParams) (createResult, error)
}

type publisher interface {
	Publish(ctx context.Context, event dispatch.Keyed)
}

// Handler serves the POST /api/library/cards endpoint.
type Handler struct {
	store    creator
	events   publisher
	bind     func(r *http.Request, i any) error
	validate func(req request) error
}

// NewHandler returns a Handler that uses s for storage and publishes each
// card it creates to p.
func NewHandler(s creator, p publisher) *Handler {
	return &Handler{
		store:    s,
		events:   p,
		bind:     bind,
		validate: validate,
	}
}

// Handle sanitizes and validates the JSON title and description, inserts the
// card, owned by the user that authn.UserID reports (ADR 0055), publishes it
// as stored, as a contract.CardCreated, which the event stream carries to the
// owner (ADR 0065), and responds 201 with the card as stored in the body, as
// its GET returns it (ADR 0072), and its URL in the Location header. The event
// is published once the store has returned, so only a stored card is; a
// subscriber can't fail the request (ADR 0066).
// Invalid input gets 400. An oversized body (413) or an unsupported
// Content-Type (415) is returned for the pipeline's error handler to report.
// The API rejects anonymous requests before Handle runs; the handler still
// checks UserID's ok as a safeguard, so the store never runs without an
// owner, and returns 401 unauthenticated without one.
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

	h.events.Publish(ctx, toEvent(data, ownerID))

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

// toResp returns the card with its timestamps in UTC, which JSON encodes as
// RFC 3339.
func toResp(data createResult) response {
	return response{
		ID:           data.ID,
		Title:        data.Title,
		Description:  data.Description,
		CreatedAt:    data.CreatedAt.UTC(),
		UpdatedAt:    data.UpdatedAt.UTC(),
		ChangeNumber: data.ChangeNumber,
	}
}

func toEvent(data createResult, ownerID string) contract.CardCreated {
	return contract.CardCreated{
		ID:           data.ID,
		OwnerID:      ownerID,
		Title:        data.Title,
		Description:  data.Description,
		CreatedAt:    data.CreatedAt,
		UpdatedAt:    data.UpdatedAt,
		ChangeNumber: data.ChangeNumber,
	}
}
