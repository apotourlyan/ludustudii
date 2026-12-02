// Package login implements logging in: starting a session for an email and
// password.
package login

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/sanitizer"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
	"github.com/apotourlyan/ludustudii/internal/services/identity/sessions"
)

type request struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userResponse struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type response struct {
	ID        string       `json:"id"`
	ExpiresAt time.Time    `json:"expires_at"`
	User      userResponse `json:"user"`
}

type finder interface {
	FindByEmail(ctx context.Context, email string) (user, error)
}

type verifier interface {
	Verify(ctx context.Context, password, encoded string) (bool, error)
}

type starter interface {
	Start(ctx context.Context, w http.ResponseWriter, userID string) (sessions.Session, error)
}

// Handler serves the POST /api/sessions endpoint.
type Handler struct {
	store    finder
	hasher   verifier
	sessions starter
	bind     func(r *http.Request, i any) error
	validate func(req request) error
}

// NewHandler returns a Handler that finds users in s, verifies their
// passwords with h and starts their sessions with sm.
func NewHandler(s finder, h verifier, sm starter) *Handler {
	return &Handler{
		store:    s,
		hasher:   h,
		sessions: sm,
		bind:     bind,
		validate: validate,
	}
}

// Handle logs a user in: it canonicalizes the JSON email and password and
// checks only that both are present and not too long (400). An unknown email
// and a wrong password both return 401 invalid_credentials. Otherwise it
// starts a session, which sets the session cookie, and responds 201 with the
// session in the body. An oversized body (413) or an unsupported
// Content-Type (415) is returned for the router's error handler to report,
// as are store, verification and session errors, such as the request ending
// while it waits for a hashing slot.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()

	var req request
	if err := h.bind(r, &req); err != nil {
		return err
	}

	sanitize(&req)

	if err := h.validate(req); err != nil {
		return httpkit.Validation(err)
	}

	u, err := h.store.FindByEmail(ctx, req.Email)
	if errors.Is(err, kit.ErrNotFound) {
		return httpkit.ErrInvalidCredentials
	}
	if err != nil {
		return err
	}

	ok, err := h.hasher.Verify(ctx, req.Password, u.PasswordHash)
	if err != nil {
		return err
	}
	if !ok {
		return httpkit.ErrInvalidCredentials
	}

	s, err := h.sessions.Start(ctx, w, u.ID)
	if err != nil {
		return err
	}

	return httpkit.JSON(w, http.StatusCreated, response{
		ID:        s.ID,
		ExpiresAt: s.ExpiresAt.UTC(),
		User:      userResponse{ID: u.ID, Email: u.Email},
	})
}

func bind(r *http.Request, i any) error {
	return httpkit.BindJSON(r, i)
}

func validate(req request) error {
	return errors.Join(
		domain.ValidateLoginEmail(req.Email),
		domain.ValidateLoginPassword(req.Password),
	)
}

// sanitize canonicalizes the email as registration stores it, so the lookup
// is exact, and the password as registration hashes it.
func sanitize(req *request) {
	req.Email = sanitizer.Email(req.Email)
	// A password is verified as typed, so it is normalized but never trimmed.
	req.Password = sanitizer.Normalize(req.Password)
}
