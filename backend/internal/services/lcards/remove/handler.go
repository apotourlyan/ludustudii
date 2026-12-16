// Package remove implements deleting a learning card.
package remove

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/domain"
)

type deleter interface {
	Delete(ctx context.Context, p deleteParams) error
}

type publisher interface {
	Publish(userID string, event []byte)
}

// Handler serves the DELETE /api/library/cards/{id} endpoint.
type Handler struct {
	store           deleter
	events          publisher
	validateParamID func(id string) error
	encode          func(e domain.Event) ([]byte, error)
}

// NewHandler returns a Handler that uses s for storage and publishes each
// card it deletes to p.
func NewHandler(s deleter, p publisher) *Handler {
	return &Handler{
		store:           s,
		events:          p,
		validateParamID: validateParamID,
		encode:          domain.EncodeEvent,
	}
}

// Handle deletes the card whose ID is the {id} path parameter, publishes its
// card.deleted event, with the card's ID, to the owner's event streams (ADR
// 0065), and responds 204, 400 for an invalid ID, or 404 for an ID the user
// that authn.UserID reports has no card with. Someone else's card is not
// found, exactly like one that doesn't exist (ADR 0055). The event is
// published once the store has returned, and only when it deleted a card, so
// a 404 publishes nothing; a failure to encode it is logged without failing
// the request. The API rejects anonymous requests before Handle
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

	if event, err := h.encode(toEvent(id)); err != nil {
		slog.ErrorContext(ctx, "Failed to encode a card event", "event", domain.EventCardDeleted, "error", err)
	} else {
		h.events.Publish(ownerID, event)
	}

	return httpkit.NoContent(w, http.StatusNoContent)
}

func validateParamID(id string) error {
	return validator.UUID7("id", id)
}

func toEvent(id string) domain.CardDeletedEventData {
	return domain.CardDeletedEventData{ID: id}
}
