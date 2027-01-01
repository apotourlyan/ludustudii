// Package changes implements asking for the changes to a user's learning cards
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
	// Since is nil when it's missing.
	Since *int
}

type card struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	ChangeNumber int64     `json:"change_number"`
}

// deletion is a deleted card as its deletion's answer and event have it.
type deletion struct {
	ID           string `json:"id"`
	ChangeNumber int64  `json:"change_number"`
}

type response struct {
	Reload  bool       `json:"reload"`
	Changed []card     `json:"changed"`
	Deleted []deletion `json:"deleted"`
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

// Handle responds 200 with the changes to the cards of the user that
// authn.UserID reports after the change numbered since, a query parameter: the
// cards created or updated, as they are now, and those deleted, each with its
// ID and the number of its deletion. domain.LatestChangeHeader has the number
// of the user's latest change when they were read. When a card deleted after
// since was removed for good, or more than domain.ChangesLimit cards were
// created, updated or deleted, the answer says to reload instead, and has no
// changes (ADR 0080). Someone else's changes are never told (ADR 0055). A
// missing or invalid since gets 400. The API rejects anonymous requests before
// Handle runs; the handler still checks UserID's ok as a safeguard, so the
// store never runs without an owner, and returns 401 unauthenticated without
// one.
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

func parse(r *http.Request) (request, error) {
	since, err := httpkit.BindQueryIntOptional(r, "since")
	if err != nil {
		return request{}, err
	}
	return request{Since: since}, nil
}

// validate requires since: a client that knows no change has nothing to ask
// about, and lists its cards.
func validate(req request) error {
	return validator.Validate(
		validator.Pointer("since", req.Since, validator.FieldOf(domain.ValidateSince)),
	)
}

// toParams takes a request that validate passed, whose since isn't nil.
func toParams(req request, ownerID string) listChangesParams {
	return listChangesParams{OwnerID: ownerID, Since: int64(*req.Since), Limit: domain.ChangesLimit}
}

func toResp(data listChangesResult) response {
	// A nil slice would serialize to null instead of [].
	changed := make([]card, 0, len(data.Changed))
	for _, c := range data.Changed {
		changed = append(changed, toCard(c))
	}
	deleted := make([]deletion, 0, len(data.Deleted))
	for _, c := range data.Deleted {
		deleted = append(deleted, deletion(c))
	}
	return response{Reload: data.Reload, Changed: changed, Deleted: deleted}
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
