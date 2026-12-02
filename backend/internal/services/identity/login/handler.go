// Package login implements logging in: starting a session for an email and
// password.
package login

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/sanitizer"
	"github.com/apotourlyan/ludustudii/internal/kit/token"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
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

type store interface {
	FindUser(ctx context.Context, email string) (findUserResult, error)
	UpdatePasswordHash(ctx context.Context, userID, hash string) error
	CreateSession(ctx context.Context, p createSessionParams) (createSessionResult, error)
}

type hasher interface {
	Hash(ctx context.Context, password string) (string, error)
	Verify(ctx context.Context, password, encoded string) (bool, error)
	VerifyDummy(ctx context.Context, password string) error
	NeedsRehash(encoded string) bool
}

// Handler serves the POST /api/sessions endpoint.
type Handler struct {
	store    store
	hasher   hasher
	policy   domain.SessionPolicy
	now      func() time.Time
	log      *slog.Logger
	bind     func(r *http.Request, i any) error
	validate func(req request) error
}

// NewHandler returns a Handler that finds users, stores their rehashed
// passwords and their sessions in s, verifies and rehashes their passwords
// with h, expires sessions by p on the system clock, and logs to the default
// logger.
func NewHandler(s store, h hasher, p domain.SessionPolicy) *Handler {
	return &Handler{
		store:    s,
		hasher:   h,
		policy:   p,
		now:      time.Now,
		log:      slog.Default(),
		bind:     bind,
		validate: validate,
	}
}

// Handle logs a user in: it canonicalizes the JSON email and password and
// checks only that both are present and not too long (400). An unknown
// email and a wrong password both return 401 invalid_credentials, and take
// as long: for an unknown email, the hasher verifies the password against
// its dummy hash. After a correct password whose stored hash has parameters
// other than the hasher's, it hashes the password again and stores the new
// hash. A failure of either only logs a warning and the login goes on: the
// user has proved the password, and the next login tries again. It then
// stores a new session, last used now, with the hash of a new token, sets
// the session cookie carrying the token, and responds 201 with the session
// in the body and the current session's URL in the Location header. When
// storing the session fails, it sets no cookie. An oversized body (413) or
// an unsupported Content-Type (415) is returned for the router's error
// handler to report, as are store, verification and session errors, such as
// the request ending while it waits for a hashing slot.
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

	u, err := h.store.FindUser(ctx, req.Email)
	if errors.Is(err, kit.ErrNotFound) {
		if err := h.hasher.VerifyDummy(ctx, req.Password); err != nil {
			return err
		}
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

	if h.hasher.NeedsRehash(u.PasswordHash) {
		h.rehash(ctx, u.ID, req.Password)
	}

	tok := token.New()
	// A new session is created and last used now; the times differ once a
	// used session is extended.
	now := h.now()
	s, err := h.store.CreateSession(ctx, createSessionParams{
		UserID:     u.ID,
		TokenHash:  tok.Hash,
		LastSeenAt: now,
		ExpiresAt:  h.policy.ExpiresAt(now, now),
	})
	if err != nil {
		return err
	}
	http.SetCookie(w, domain.SessionCookie(tok.Value, h.policy))
	w.Header().Set("Location", domain.CurrentSessionPath)

	return httpkit.JSON(w, http.StatusCreated, response{
		ID:        s.ID,
		ExpiresAt: s.ExpiresAt.UTC(),
		User:      userResponse{ID: u.ID, Email: u.Email},
	})
}

// rehash stores a new hash of password, under the hasher's parameters, for
// the user with userID. A failure only logs a warning: the login goes on,
// and the next one tries again.
func (h *Handler) rehash(ctx context.Context, userID, password string) {
	encoded, err := h.hasher.Hash(ctx, password)
	if err == nil {
		err = h.store.UpdatePasswordHash(ctx, userID, encoded)
	}
	if err != nil {
		h.log.WarnContext(ctx, "Rehashing a password failed", "error", err)
	}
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
