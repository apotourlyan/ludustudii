// Package clienterrors implements client app error reports: logging the
// failures the client app sends (ADR 0057).
package clienterrors

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
)

type request struct {
	Reports []report `json:"reports"`
}

type report struct {
	Kind       string    `json:"kind"`
	Message    string    `json:"message"`
	Stack      string    `json:"stack"`
	OccurredAt time.Time `json:"occurred_at"`
	Route      string    `json:"route"`
	// StreamConnected is a pointer so an absent one, from a client that
	// doesn't send it, isn't taken for a stream that wasn't connected.
	StreamConnected *bool          `json:"stream_connected"`
	AppLoadID       string         `json:"app_load_id"`
	AppVersion      string         `json:"app_version"`
	Count           int            `json:"count"`
	FailedRequest   *failedRequest `json:"failed_request"`
	Trail           []trailEntry   `json:"trail"`
}

type failedRequest struct {
	Status    int    `json:"status"`
	Code      string `json:"code"`
	RequestID string `json:"request_id"`
}

type trailEntry struct {
	At     time.Time         `json:"at"`
	Kind   string            `json:"kind"`
	Route  string            `json:"route"`
	Params map[string]string `json:"params"`
	Method string            `json:"method"`
	Path   string            `json:"path"`
	// Status is a pointer so a status of 0, which is out of range, isn't
	// taken for an absent one.
	Status    *int   `json:"status"`
	RequestID string `json:"request_id"`
	Message   string `json:"message"`
	// SessionChange, SessionEndSource and StreamState are pointers so an
	// empty one, which isn't one of their values, isn't taken for an absent
	// one.
	SessionChange    *string `json:"session_change"`
	SessionEndSource *string `json:"session_end_source"`
	StreamState      *string `json:"stream_state"`
}

// clientLimit limits each client's requests, such as the Pick of ByClient.
type clientLimit interface {
	Allow(r *http.Request, now time.Time) (bool, time.Duration)
}

// serverLimit limits every client's requests together, such as a
// ratelimit.Global with ServerEpisodes.
type serverLimit interface {
	Allow(now time.Time) (bool, time.Duration)
}

// Handler serves the POST /api/client-errors endpoint.
type Handler struct {
	log      *slog.Logger
	client   clientLimit
	server   serverLimit
	now      func() time.Time
	bind     func(r *http.Request, i any) error
	validate func(req request) error
}

// NewHandler returns a Handler that writes reports to log and limits the
// requests that send them by client, each client's own limit, and by
// server, the server-wide one, on the system clock.
func NewHandler(log *slog.Logger, client clientLimit, server serverLimit) *Handler {
	return &Handler{
		log:      log,
		client:   client,
		server:   server,
		now:      time.Now,
		bind:     bind,
		validate: validate,
	}
}

// Handle logs a batch of client error reports. First, before reading the
// body, it counts the request against its client's own limit and then
// against the server-wide one, and past either returns 429
// too_many_requests with Retry-After from the limit that refused, logging
// nothing. The client's own limit comes first, so one client's flood stops
// there and leaves the server-wide limit to the others; a request refused
// server-wide has spent its own token. Every request counts once, however
// many reports it carries, and malformed ones too, since the limits bound
// load as much as records. A body declared over domain.MaxBodyBytes never
// reaches Handle: the route's body limit refuses it first (see
// telemetry.Service.RegisterRoutes).
//
// It then binds the JSON body strictly: unknown fields at any depth are a
// binding error (400), an unsupported Content-Type is 415, and a body that
// runs past the route's limit as it's read is 413 payload_too_large. It
// checks every field against its limits (400 validation_error, naming a
// field by its path, such as reports[0].trail[2].message), and logs nothing
// unless the whole batch is valid: a batch with one field over its limit is
// refused whole, so the client fits its reports to the limits before
// sending (ADR 0057). A list out of its count is reported alone, and
// validation stops at validator.DefaultMaxErrors errors, reporting the
// first in the order of the request's fields
// (ADR 0058). Fields are logged as sent: they aren't canonicalized, since
// they describe a failure rather than being stored for users.
//
// Each report becomes one record at error level with the message "client
// error" and the report's fields under a client group, with their JSON
// names; absent optional fields are left out. The record is written with
// the request's context, so it carries the request's ID and, when it has a
// session, its user_id and session_id (ADR 0056); a report never names a
// user. It answers 202 without a body. Errors are returned for the pipeline's
// error handler to report.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	now := h.now()
	if ok, wait := h.client.Allow(r, now); !ok {
		return httpkit.TooManyRequests(wait)
	}
	if ok, wait := h.server.Allow(now); !ok {
		return httpkit.TooManyRequests(wait)
	}

	var req request
	if err := h.bind(r, &req); err != nil {
		return err
	}
	if err := h.validate(req); err != nil {
		return httpkit.Validation(err)
	}

	ctx := r.Context()
	for _, rep := range req.Reports {
		h.log.LogAttrs(ctx, slog.LevelError, "client error", slog.Attr{Key: "client", Value: reportLogValue(rep)})
	}
	return httpkit.NoContent(w, http.StatusAccepted)
}

func bind(r *http.Request, i any) error {
	return httpkit.BindJSON(r, i)
}
