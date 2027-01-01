// Package changes implements asking what changed in a user's learning cards
// since a change they know (ADR 0080).
package changes

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/domain"
)

type request struct {
	Since int
}

type card struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	ChangeNumber int64     `json:"change_number"`
}

type response struct {
	Reload     bool     `json:"reload"`
	Cards      []card   `json:"cards"`
	DeletedIDs []string `json:"deleted_ids"`
}

type store interface {
	ListChanges(ctx context.Context, p listChangesParams) (listChangesResult, error)
}

// Handler serves the GET /api/library/cards/changes endpoint.
type Handler struct {
	store    store
	parse    func(r *http.Request) (request, error)
	validate func(req request) error
}

// NewHandler returns a Handler that uses s for storage.
func NewHandler(s store) *Handler {
	return &Handler{store: s, parse: parse, validate: validate}
}

// Handle responds 200 with what changed in the cards of the user that
// authn.UserID reports after the change numbered since, a query parameter: the
// cards created or updated, as they are now, and the IDs of those deleted.
// domain.LatestChangeHeader has the number of the user's latest change when
// they were read. When a card deleted after since was removed for good, or more
// than domain.ChangesLimit cards changed, the answer says to reload instead,
// and has no changes (ADR 0080). Someone else's changes are never told (ADR
// 0055). A missing or invalid since gets 400. The API rejects anonymous
// requests before Handle runs; the handler still checks UserID's ok as a
// safeguard, so the store never runs without an owner, and returns 401
// unauthenticated without one.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()

	ownerID, ok := authn.UserID(ctx)
	if !ok {
		return httpkit.ErrUnauthenticated
	}

	req, err := h.parse(r)
	if err != nil {
		return err
	}

	if err := h.validate(req); err != nil {
		return httpkit.Validation(err)
	}

	data, err := h.store.ListChanges(ctx, toParams(req, ownerID))
	if err != nil {
		return err
	}

	w.Header().Set(domain.LatestChangeHeader, strconv.FormatInt(data.LatestChange, 10))
	return httpkit.JSON(w, http.StatusOK, toResp(data))
}

// parse reads since, which has no default: a client that knows no change has
// nothing to ask about, and lists its cards.
func parse(r *http.Request) (request, error) {
	if err := validator.Required("since", r.URL.Query().Get("since")); err != nil {
		return request{}, httpkit.Validation(err)
	}
	since, err := httpkit.BindQueryInt(r, "since", 0)
	if err != nil {
		return request{}, err
	}
	return request{Since: since}, nil
}

func validate(req request) error {
	return validator.Validate(
		validator.Field("since", req.Since, domain.ValidateSince),
	)
}

func toParams(req request, ownerID string) listChangesParams {
	return listChangesParams{OwnerID: ownerID, Since: int64(req.Since), Limit: domain.ChangesLimit}
}

func toResp(data listChangesResult) response {
	cards := make([]card, 0, len(data.Cards))
	for _, c := range data.Cards {
		cards = append(cards, toCard(c))
	}
	// A nil slice would serialize to null instead of [].
	deletedIDs := append(make([]string, 0, len(data.DeletedIDs)), data.DeletedIDs...)
	return response{Reload: data.Reload, Cards: cards, DeletedIDs: deletedIDs}
}

// toCard returns the card with its timestamps in UTC, which JSON encodes as
// RFC 3339.
func toCard(data changedCard) card {
	return card{
		ID:           data.ID,
		Title:        data.Title,
		Description:  data.Description,
		CreatedAt:    data.CreatedAt.UTC(),
		UpdatedAt:    data.UpdatedAt.UTC(),
		ChangeNumber: data.ChangeNumber,
	}
}
