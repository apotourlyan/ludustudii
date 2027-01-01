// Package remove implements deleting a learning card.
package remove

import (
	"context"
	"net/http"
	"strings"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/contract"
)

type response struct {
	ID           string `json:"id"`
	ChangeNumber int64  `json:"change_number"`
}

type deleter interface {
	Delete(ctx context.Context, p deleteParams) (int64, error)
}

type publisher interface {
	Publish(ctx context.Context, event dispatch.Keyed)
}

// Handler serves the DELETE /api/library/cards/{id} endpoint.
type Handler struct {
	store           deleter
	events          publisher
	validateParamID func(id string) error
}

// NewHandler returns a Handler that uses s for storage and publishes each
// card it deletes to p.
func NewHandler(s deleter, p publisher) *Handler {
	return &Handler{
		store:           s,
		events:          p,
		validateParamID: validateParamID,
	}
}

// Handle deletes the card whose ID is the {id} path parameter, publishes it as
// a contract.CardDeleted, which the event stream carries to the owner (ADR
// 0065), and responds 200 with the card's ID and the deletion's number, as the
// event has them (ADR 0080), 400 for an invalid ID, or 404 for an ID the user
// that authn.UserID reports has no card with. Someone else's card is not
// found, exactly like one that doesn't exist (ADR 0055). The event is
// published once the store has returned, and only when it deleted a card, so a
// 404 publishes nothing; a subscriber can't fail the request (ADR 0066). The
// API rejects anonymous requests before Handle runs; the handler still checks
// UserID's ok as a safeguard, so the store never runs without an owner, and
// returns 401 unauthenticated without one.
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

	number, err := h.store.Delete(ctx, deleteParams{ID: id, OwnerID: ownerID})
	if err != nil {
		return err
	}

	h.events.Publish(ctx, toEvent(id, ownerID, number))

	return httpkit.JSON(w, http.StatusOK, toResp(id, number))
}

func validateParamID(id string) error {
	return validator.UUID7("id", id)
}

func toResp(id string, number int64) response {
	return response{ID: id, ChangeNumber: number}
}

func toEvent(id, ownerID string, number int64) contract.CardDeleted {
	return contract.CardDeleted{ID: id, OwnerID: ownerID, ChangeNumber: number}
}
