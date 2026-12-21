// Package register implements registering a user.
package register

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/sanitizer"
	"github.com/apotourlyan/ludustudii/internal/kit/token"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

type request struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type response struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type creator interface {
	Create(ctx context.Context, p createParams) (createResult, error)
}

type publisher interface {
	Publish(ctx context.Context, event dispatch.Keyed)
}

type hasher interface {
	Hash(ctx context.Context, password string) (string, error)
}

type limiter interface {
	Allow(key string, now time.Time) (bool, time.Duration)
}

// Handler serves the POST /api/users endpoint.
type Handler struct {
	store    creator
	hasher   hasher
	policy   domain.SessionPolicy
	ipLimit  limiter
	events   publisher
	now      func() time.Time
	bind     func(r *http.Request, i any) error
	validate func(req request) error
}

// NewHandler returns a Handler that stores users and their first sessions
// in s, hashes passwords with h, expires sessions by p, limits
// registrations per client IP by ipLimit and publishes each session it
// deletes to events, on the system clock.
func NewHandler(s creator, h hasher, p domain.SessionPolicy, ipLimit limiter, events publisher) *Handler {
	return &Handler{
		store:    s,
		hasher:   h,
		policy:   p,
		ipLimit:  ipLimit,
		events:   events,
		now:      time.Now,
		bind:     bind,
		validate: validate,
	}
}

// Handle registers a user and logs it in. First, before reading the body, it
// counts the attempt against the client's per-IP limit, keyed by
// httpkit.ClientNetwork, and past the limit returns 429 too_many_requests
// with Retry-After (ADR 0048). Every attempt counts, malformed ones and taken
// emails too, so probing which emails have accounts can't avoid the limit.
//
// It canonicalizes and validates the JSON email and password (400 for
// invalid ones, including an email that has an account), and stores the user
// with its password hash and a new session, last used now, with the hash of
// a new token. If the request carries a session cookie whose value is a
// token, the store deletes that token's session, whoever it belongs to, so a
// token planted before the registration is worthless after it. Once all of
// this is stored, it publishes the session the store deleted as a
// contract.SessionDeleted, replaced, which ends the session's event streams
// (ADR 0065); a subscriber can't fail the registration (ADR 0066). Only then
// does it set the session cookie carrying the new token, and respond 201
// with the user in the body and the current user's URL in the Location
// header. An oversized body (413) or an unsupported
// Content-Type (415) is returned for the router's error handler to report,
// as are hashing and store errors, such as the request ending while it waits
// for a hashing slot. A taken email or a store error sets no cookie and
// leaves the carried session alone.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	now := h.now()

	if ok, wait := h.ipLimit.Allow(httpkit.ClientNetwork(r), now); !ok {
		return httpkit.TooManyRequests(wait)
	}

	var req request
	if err := h.bind(r, &req); err != nil {
		return err
	}

	sanitize(&req)

	if err := h.validate(req); err != nil {
		return httpkit.Validation(err)
	}

	hash, err := h.hasher.Hash(ctx, req.Password)
	if err != nil {
		return err
	}

	tok := token.New()
	// A new session is created and last used now, when the registration
	// started; the times differ once a used session is extended.
	data, err := h.store.Create(ctx, createParams{
		Email:            req.Email,
		PasswordHash:     hash,
		TokenHash:        tok.Hash,
		LastSeenAt:       now,
		ExpiresAt:        h.policy.ExpiresAt(now, now),
		CarriedTokenHash: domain.SessionTokenHash(r),
	})
	if errors.Is(err, domain.ErrEmailTaken) {
		return httpkit.Validation(validator.NewFieldError("email", domain.CodeTaken, err))
	}
	if err != nil {
		return err
	}
	if data.Deleted != nil {
		h.events.Publish(ctx, toEvent(*data.Deleted))
	}

	http.SetCookie(w, domain.SessionCookie(tok.Value, h.policy))
	w.Header().Set("Location", domain.CurrentUserPath)
	return httpkit.JSON(w, http.StatusCreated, toResp(data))
}

func bind(r *http.Request, i any) error {
	return httpkit.BindJSON(r, i)
}

func validate(req request) error {
	return validator.Validate(
		validator.Field("email", req.Email, domain.ValidateEmail),
		validator.Field("password", req.Password, domain.ValidatePassword),
	)
}

func sanitize(req *request) {
	req.Email = sanitizer.Email(req.Email)
	// A password is hashed as typed, so it is normalized but never trimmed.
	req.Password = sanitizer.Normalize(req.Password)
}

func toResp(data createResult) response {
	return response{ID: data.ID, Email: data.Email}
}

func toEvent(data deleteSessionResult) contract.SessionDeleted {
	return contract.SessionDeleted{UserID: data.UserID, SessionID: data.SessionID, Replaced: true}
}
