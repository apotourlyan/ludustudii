// Package get implements fetching a single learning card.
package get

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/domain"
)

type response struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	ChangeNumber int64     `json:"change_number"`
}

type getter interface {
	Get(ctx context.Context, p getParams) (getResult, error)
}

// Handler serves the GET /api/library/cards/{id} endpoint.
type Handler struct {
	store           getter
	validateParamID func(id string) error
}

// NewHandler returns a Handler that uses s for storage.
func NewHandler(s getter) *Handler {
	return &Handler{store: s, validateParamID: validateParamID}
}

// Handle responds 200 with the card whose ID is the {id} path parameter, and
// the number of the user's last change that it's current to in
// domain.ChangeNumberHeader (ADR 0080), 400 if the ID is not a UUIDv7
// (case-insensitive) and 404 if the user that authn.UserID reports has no card
// with it. Someone else's card is not found, exactly like one that doesn't
// exist (ADR 0055). The API rejects anonymous requests before Handle runs; the
// handler still checks UserID's ok as a safeguard, so the store never runs
// without an owner, and returns 401 unauthenticated without one.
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

	data, err := h.store.Get(ctx, getParams{ID: id, OwnerID: ownerID})
	if err != nil {
		return err
	}

	w.Header().Set(domain.ChangeNumberHeader, strconv.FormatInt(data.LatestChange, 10))
	return httpkit.JSON(w, http.StatusOK, toResp(data))
}

func validateParamID(id string) error {
	return validator.UUID7("id", id)
}

// toResp returns the card with its timestamps in UTC, which JSON encodes as
// RFC 3339.
func toResp(data getResult) response {
	return response{
		ID:           data.ID,
		Title:        data.Title,
		Description:  data.Description,
		CreatedAt:    data.CreatedAt.UTC(),
		UpdatedAt:    data.UpdatedAt.UTC(),
		ChangeNumber: data.ChangeNumber,
	}
}
