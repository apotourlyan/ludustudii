// Package login implements logging in: starting a session for an email and
// password.
package login

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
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

type userResponse struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type response struct {
	ID        string       `json:"id"`
	ExpiresAt time.Time    `json:"expires_at"`
	EndsAt    time.Time    `json:"ends_at"`
	User      userResponse `json:"user"`
}

type store interface {
	FindUser(ctx context.Context, email string) (findUserResult, error)
	UpdatePasswordHash(ctx context.Context, userID, hash string) error
	DeleteSession(ctx context.Context, tokenHash []byte) (*deleteSessionResult, error)
	CreateSession(ctx context.Context, p createSessionParams) (createSessionResult, error)
}

type publisher interface {
	Publish(ctx context.Context, event dispatch.Keyed)
}

type hasher interface {
	Hash(ctx context.Context, password string) (string, error)
	Verify(ctx context.Context, password, encoded string) (bool, error)
	VerifyDummy(ctx context.Context, password string) error
	NeedsRehash(encoded string) bool
}

type limiter interface {
	Allow(key string, now time.Time) (bool, time.Duration)
}

type failureLimiter interface {
	Check(key string, now time.Time) (bool, time.Duration)
	Take(key string, now time.Time)
}

// Limits are the login limits (ADR 0048).
type Limits struct {
	PerIP      limiter        // login attempts per client IP
	PerAccount failureLimiter // failed logins per account (canonical email)
}

// Handler serves the POST /api/sessions endpoint.
type Handler struct {
	store    store
	hasher   hasher
	policy   domain.SessionPolicy
	limits   Limits
	events   publisher
	now      func() time.Time
	bind     func(r *http.Request, i any) error
	validate func(req request) error
}

// NewHandler returns a Handler that finds users, stores their rehashed
// passwords, and deletes and stores their sessions in s, verifies and
// rehashes their passwords with h, expires sessions by p, limits logins by
// l and publishes each session it deletes to events, on the system clock.
func NewHandler(s store, h hasher, p domain.SessionPolicy, l Limits, events publisher) *Handler {
	return &Handler{
		store:    s,
		hasher:   h,
		policy:   p,
		limits:   l,
		events:   events,
		now:      time.Now,
		bind:     bind,
		validate: validate,
	}
}

// Handle logs a user in. First, before reading the body, it counts the
// attempt against the client's per-IP limit, keyed by httpkit.ClientNetwork,
// and past the limit returns 429 too_many_requests with Retry-After. Every
// attempt counts, malformed ones too, because the limit bounds load as much
// as guessing. After validation and before looking the user up, it checks
// the account's limit on failed logins, keyed by the canonical email, and
// past the limit returns 429 too_many_requests with Retry-After: checked
// before the password, a limited account can't be probed at all.
//
// It canonicalizes the JSON email and password and checks only that both
// are present and not too long (400). An oversized body (413) or an
// unsupported Content-Type (415) is returned for the pipeline's error
// handler to report.
//
// An unknown email and a wrong password both return 401
// invalid_credentials, and take as long: for an unknown email, the hasher
// verifies the password against its dummy hash. Both take a token from the
// account's limit, so it doesn't tell them apart either, while a success
// takes none, so a user who logs in often isn't limited. Check and Take
// aren't atomic, so concurrent attempts can slightly exceed the account's
// limit; the per-IP limit and the cap on concurrent hashes bound that, and
// it's accepted. After a correct password whose stored hash has parameters
// other than the hasher's, it hashes the password again and stores the new
// hash before the session starts.
//
// If the request carries a session cookie whose value is a token, it
// deletes that token's session, whoever it belongs to, so a token planted
// before the login is worthless after it, and publishes the session it
// deleted as a contract.SessionDeleted, replaced, which ends the session's
// event streams (ADR 0065), after the deletion; a subscriber can't fail the
// login (ADR 0066). It then stores a new session,
// last used now, with the hash of a new token, sets the session cookie
// carrying the token, and responds 201 with the session in the body and the
// current session's URL in the Location header. Store, verification,
// rehashing and session errors, such as the request ending while it waits
// for a hashing slot, are returned for the pipeline's error handler to
// report. A failed rehash or deletion is returned like any other error, so
// no session is created, and when storing the session fails, it sets no
// cookie.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	now := h.now()

	if ok, wait := h.limits.PerIP.Allow(httpkit.ClientNetwork(r), now); !ok {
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

	if ok, wait := h.limits.PerAccount.Check(req.Email, now); !ok {
		return httpkit.TooManyRequests(wait)
	}

	u, err := h.store.FindUser(ctx, req.Email)
	if errors.Is(err, kit.ErrNotFound) {
		if err := h.hasher.VerifyDummy(ctx, req.Password); err != nil {
			return err
		}
		h.limits.PerAccount.Take(req.Email, now)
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
		h.limits.PerAccount.Take(req.Email, now)
		return httpkit.ErrInvalidCredentials
	}

	if h.hasher.NeedsRehash(u.PasswordHash) {
		encoded, err := h.hasher.Hash(ctx, req.Password)
		if err != nil {
			return err
		}
		if err := h.store.UpdatePasswordHash(ctx, u.ID, encoded); err != nil {
			return err
		}
	}

	if carried, ok := domain.SessionToken(r); ok {
		deleted, err := h.store.DeleteSession(ctx, carried.Hash)
		if err != nil {
			return err
		}
		if deleted != nil {
			h.events.Publish(ctx, toEvent(*deleted))
		}
	}

	tok := token.New()
	// A new session is created and last used now, when the login started;
	// the times differ once a used session is extended.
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

	return httpkit.JSON(w, http.StatusCreated, toResp(u, s, h.policy.EndsAt(s.CreatedAt)))
}

func bind(r *http.Request, i any) error {
	return httpkit.BindJSON(r, i)
}

func validate(req request) error {
	return validator.Validate(
		validator.Field("email", req.Email, domain.ValidateLoginEmail),
		validator.Field("password", req.Password, domain.ValidateLoginPassword),
	)
}

// sanitize canonicalizes the email as registration stores it, so the lookup
// is exact, and the password as registration hashes it.
func sanitize(req *request) {
	req.Email = sanitizer.Email(req.Email)
	// A password is verified as typed, so it is normalized but never trimmed.
	req.Password = sanitizer.Normalize(req.Password)
}

// toResp returns the session with its user and its end, endsAt, with its
// expiry and end in UTC, which JSON encodes as RFC 3339.
func toResp(u findUserResult, s createSessionResult, endsAt time.Time) response {
	return response{
		ID:        s.ID,
		ExpiresAt: s.ExpiresAt.UTC(),
		EndsAt:    endsAt.UTC(),
		User:      userResponse{ID: u.ID, Email: u.Email},
	}
}

func toEvent(data deleteSessionResult) contract.SessionDeleted {
	return contract.SessionDeleted{UserID: data.UserID, SessionID: data.SessionID, Replaced: true}
}
