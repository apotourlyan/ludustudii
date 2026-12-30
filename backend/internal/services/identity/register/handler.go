// Package register implements registering a user.
package register

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/sanitizer"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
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
	ipLimit  limiter
	now      func() time.Time
	bind     func(r *http.Request, i any) error
	validate func(req request) error
}

// NewHandler returns a Handler that stores users in s, hashes passwords with
// h and limits registrations per client IP by ipLimit, on the system clock.
func NewHandler(s creator, h hasher, ipLimit limiter) *Handler {
	return &Handler{
		store:    s,
		hasher:   h,
		ipLimit:  ipLimit,
		now:      time.Now,
		bind:     bind,
		validate: validate,
	}
}

// Handle creates an account, and nothing else: the user logs in to it with a
// login of its own (ADR 0068). First, before reading the body, it counts the
// attempt against the client's per-IP limit, keyed by
// httpkit.ClientNetwork, and past the limit returns 429 too_many_requests
// with Retry-After (ADR 0048). Every attempt counts, malformed ones and taken
// emails too, so probing which emails have accounts can't avoid the limit.
//
// Then, still before reading the body, it returns 403 already_logged_in when
// the request carries a valid session: only a visitor who isn't logged in can
// register. The session stays as it was, and the answer says nothing about
// the email or the password sent. An expired session, or a cookie no session
// matches, is no session (authn.CurrentSession).
//
// It canonicalizes and validates the JSON email and password (400 for
// invalid ones, including an email that has an account), stores the user
// with its password hash, and responds 201 with the user in the body. It
// sends no Location, since the user has no URL of its own, and sets no
// cookie. An oversized body (413) or an unsupported Content-Type (415) is
// returned for the pipeline's error handler to report, as are hashing and
// store errors, such as the request ending while it waits for a hashing
// slot.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()

	if ok, wait := h.ipLimit.Allow(httpkit.ClientNetwork(r), h.now()); !ok {
		return httpkit.TooManyRequests(wait)
	}
	if _, ok := authn.CurrentSession(ctx); ok {
		return httpkit.ErrAlreadyLoggedIn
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

	data, err := h.store.Create(ctx, createParams{Email: req.Email, PasswordHash: hash})
	if errors.Is(err, domain.ErrEmailTaken) {
		return httpkit.Validation(validator.NewFieldError("email", domain.CodeTaken, err))
	}
	if err != nil {
		return err
	}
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
	return response(data)
}
