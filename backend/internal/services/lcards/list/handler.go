// Package list implements listing learning cards with keyset pagination.
package list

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

type request struct {
	Limit  int
	Cursor string
}

type item struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	ChangeNumber int64     `json:"change_number"`
}

type response struct {
	Items      []item  `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

type lister interface {
	List(ctx context.Context, p listParams) (listResult, error)
}

// Handler serves the GET /api/library/cards endpoint.
type Handler struct {
	store    lister
	parse    func(r *http.Request) (request, error)
	validate func(req request) error
}

// NewHandler returns a Handler that uses s for storage.
func NewHandler(s lister) *Handler {
	return &Handler{
		store:    s,
		parse:    parse,
		validate: validate,
	}
}

// Handle responds 200 with a page of the cards of the user that authn.UserID
// reports, ordered newest first; someone else's cards are never listed (ADR
// 0055). The optional limit query parameter sets the page size
// (domain.ListMinLimit to domain.ListMaxLimit, default
// domain.ListDefaultLimit). The optional cursor is the next_cursor of the
// previous page, matched case-insensitively; next_cursor is null on the last
// page. domain.ChangeNumberHeader has the number of the user's last change
// that the page is current to, 0 when there was none (ADR 0080). Invalid
// parameters get 400. The API rejects anonymous requests before Handle runs;
// the handler still checks UserID's ok as a safeguard, so the store never runs
// without an owner, and returns 401 unauthenticated without one.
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

	sanitize(&req)

	if err := h.validate(req); err != nil {
		return httpkit.Validation(err)
	}

	data, err := h.store.List(ctx, toParams(req, ownerID))
	if err != nil {
		return err
	}

	w.Header().Set(domain.ChangeNumberHeader, strconv.FormatInt(data.LatestChange, 10))
	return httpkit.JSON(w, http.StatusOK, toResp(data))
}

func parse(r *http.Request) (request, error) {
	limit, err := httpkit.BindQueryInt(r, "limit", domain.ListDefaultLimit)
	if err != nil {
		return request{}, err
	}
	cursor := r.URL.Query().Get("cursor")
	return request{Limit: limit, Cursor: cursor}, nil
}

func validate(req request) error {
	return validator.Validate(
		validator.Field("limit", req.Limit, domain.ValidateListLimit),
		validator.Field("cursor", req.Cursor, domain.ValidateCursor),
	)
}

// sanitize lowercases the cursor, so it is accepted in any case like the
// card ID path parameter.
func sanitize(req *request) {
	req.Cursor = strings.ToLower(req.Cursor)
}

func toParams(req request, ownerID string) listParams {
	return listParams{OwnerID: ownerID, Limit: req.Limit, Cursor: req.Cursor}
}

func toResp(data listResult) response {
	items := make([]item, 0, len(data.Cards))
	for _, d := range data.Cards {
		items = append(items, toItem(d))
	}

	var next *string
	if data.NextCursor != "" {
		next = &data.NextCursor
	}

	return response{Items: items, NextCursor: next}
}

// toItem returns the card with its timestamps in UTC, which JSON encodes as
// RFC 3339.
func toItem(data listCard) item {
	return item{
		ID:           data.ID,
		Title:        data.Title,
		Description:  data.Description,
		CreatedAt:    data.CreatedAt.UTC(),
		UpdatedAt:    data.UpdatedAt.UTC(),
		ChangeNumber: data.ChangeNumber,
	}
}
