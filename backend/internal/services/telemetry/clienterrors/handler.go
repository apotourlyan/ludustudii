// Package clienterrors implements client app error reports: logging the
// failures the client app sends (ADR 0057).
package clienterrors

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry/domain"
)

type request struct {
	Reports []report `json:"reports"`
}

type report struct {
	Kind          string         `json:"kind"`
	Message       string         `json:"message"`
	Stack         string         `json:"stack"`
	OccurredAt    time.Time      `json:"occurred_at"`
	Route         string         `json:"route"`
	AppLoadID     string         `json:"app_load_id"`
	AppVersion    string         `json:"app_version"`
	Count         int            `json:"count"`
	FailedRequest *failedRequest `json:"failed_request"`
	Trail         []trailEntry   `json:"trail"`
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
	Change    string `json:"change"`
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
// load as much as records.
//
// It then reads at most domain.MaxBodyBytes of JSON body, past which it
// returns 413 payload_too_large, and binds it strictly: unknown fields at
// any depth are a binding error (400), and an unsupported Content-Type is
// 415. It checks every field against its limits (400 validation_error,
// naming a field by its path, such as reports[0].trail[2].message), and
// logs nothing unless the whole batch is valid. A list out of its count is
// reported alone, and checking stops at domain.MaxReportErrors errors, at
// most domain.MaxTrailErrors from one trail (see validator.Items). Fields
// are logged as sent: they aren't canonicalized, since they describe a
// failure rather than being stored for users.
//
// Each report becomes one record at error level with the message "client
// error" and the report's fields under a client group, with their JSON
// names; absent optional fields are left out. The record is written with
// the request's context, so it carries the request's ID and, when it has a
// session, its user_id and session_id (ADR 0056); a report never names a
// user. It answers 202 without a body. Errors are returned for the router's
// error handler to report.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	now := h.now()
	if ok, wait := h.client.Allow(r, now); !ok {
		return httpkit.TooManyRequests(wait)
	}
	if ok, wait := h.server.Allow(now); !ok {
		return httpkit.TooManyRequests(wait)
	}

	if r.ContentLength > domain.MaxBodyBytes {
		return httpkit.ErrPayloadTooLarge
	}
	r.Body = http.MaxBytesReader(w, r.Body, domain.MaxBodyBytes)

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

// validate checks every field of req against its limits, returning the
// failures joined, at most domain.MaxReportErrors of them.
func validate(req request) error {
	return validator.Items("reports", req.Reports, validator.Bounds{
		Min:       domain.MinReports,
		Max:       domain.MaxReports,
		MaxErrors: domain.MaxReportErrors,
	}, validateReport)
}

func validateReport(field string, rep report) error {
	f := func(name string) string { return field + "." + name }
	errs := []error{
		validator.OneOf(f("kind"), rep.Kind, domain.ReportKinds),
		validator.MaxLength(f("message"), rep.Message, domain.MessageMaxLength),
		validator.MaxLength(f("stack"), rep.Stack, domain.StackMaxLength),
		validator.RequiredTime(f("occurred_at"), rep.OccurredAt),
		validator.MaxLength(f("route"), rep.Route, domain.RouteMaxLength),
		validator.UUID(f("app_load_id"), rep.AppLoadID),
		validator.First(
			validator.Required(f("app_version"), rep.AppVersion),
			validator.MaxLength(f("app_version"), rep.AppVersion, domain.AppVersionMaxLength),
		),
		validator.IntRange(f("count"), rep.Count, domain.MinCount, domain.MaxCount),
		validator.NilOrPointer(f("failed_request"), rep.FailedRequest, validateFailedRequest),
		validator.Items(f("trail"), rep.Trail, validator.Bounds{
			Max:       domain.MaxTrailEntries,
			MaxErrors: domain.MaxTrailErrors,
		}, validateTrailEntry),
	}
	return errors.Join(errs...)
}

func validateFailedRequest(field string, fr failedRequest) error {
	f := func(name string) string { return field + "." + name }
	return errors.Join(
		validator.IntRange(f("status"), fr.Status, domain.MinStatus, domain.MaxStatus),
		validator.MaxLength(f("code"), fr.Code, domain.CodeMaxLength),
		validator.EmptyOrSatisfies(f("request_id"), fr.RequestID, httpkit.ValidRequestID,
			validator.CodeInvalidFormat, domain.ErrInvalidRequestID),
	)
}

func validateTrailEntry(field string, e trailEntry) error {
	f := func(name string) string { return field + "." + name }
	errs := []error{
		validator.RequiredTime(f("at"), e.At),
		validator.OneOf(f("kind"), e.Kind, domain.TrailKinds),
		validator.MaxLength(f("route"), e.Route, domain.RouteMaxLength),
		validator.MaxLength(f("method"), e.Method, domain.MethodMaxLength),
		validator.MaxLength(f("path"), e.Path, domain.PathMaxLength),
		validator.EmptyOrSatisfies(f("request_id"), e.RequestID, httpkit.ValidRequestID,
			validator.CodeInvalidFormat, domain.ErrInvalidRequestID),
		validator.MaxLength(f("message"), e.Message, domain.NoticeMaxLength),
		validator.Properties(f("params"), e.Params, validator.Bounds{Max: domain.MaxParams}, nil, validateParam),
	}
	if e.Status != nil {
		errs = append(errs, validator.IntRange(f("status"), *e.Status, domain.MinStatus, domain.MaxStatus))
	}
	if e.Change != "" {
		errs = append(errs, validator.OneOf(f("change"), e.Change, domain.SessionChanges))
	}
	return errors.Join(errs...)
}

func validateParam(field, val string) error {
	return validator.MaxLength(field, val, domain.ParamMaxLength)
}

// reportLogValue returns the report's fields as a group with their JSON
// names, leaving out the optional ones it doesn't have. The trail is a list
// of objects, each with only the fields its entry has.
func reportLogValue(rep report) slog.Value {
	attrs := []slog.Attr{
		slog.String("kind", rep.Kind),
		slog.String("message", rep.Message),
		slog.Time("occurred_at", rep.OccurredAt),
		slog.String("route", rep.Route),
		slog.String("app_load_id", rep.AppLoadID),
		slog.String("app_version", rep.AppVersion),
		slog.Int("count", rep.Count),
	}
	if rep.Stack != "" {
		attrs = append(attrs, slog.String("stack", rep.Stack))
	}
	if fr := rep.FailedRequest; fr != nil {
		attrs = append(attrs, slog.Attr{Key: "failed_request", Value: failedRequestLogValue(*fr)})
	}
	attrs = append(attrs, slog.Attr{Key: "trail", Value: trailLogValue(rep.Trail)})
	return slog.GroupValue(attrs...)
}

// failedRequestLogValue returns the failed request's fields as a group with
// their JSON names: its status always, and its code and request ID when it
// has them.
func failedRequestLogValue(fr failedRequest) slog.Value {
	attrs := []slog.Attr{slog.Int("status", fr.Status)}
	if fr.Code != "" {
		attrs = append(attrs, slog.String("code", fr.Code))
	}
	if fr.RequestID != "" {
		attrs = append(attrs, slog.String("request_id", fr.RequestID))
	}
	return slog.GroupValue(attrs...)
}

// trailLogValue returns the trail as a list of its entries' fields, each
// entry with only the fields it has, and an empty list when it has none.
func trailLogValue(trail []trailEntry) slog.Value {
	entries := make([]map[string]any, 0, len(trail))
	for _, e := range trail {
		entries = append(entries, trailEntryLogValue(e))
	}
	return slog.AnyValue(entries)
}

// trailEntryLogValue returns the entry's fields that it has, keyed by their
// JSON names. A map, unlike the entry, leaves out absent fields in both log
// formats.
func trailEntryLogValue(e trailEntry) map[string]any {
	m := map[string]any{"at": e.At, "kind": e.Kind}
	for k, v := range map[string]string{
		"route":      e.Route,
		"method":     e.Method,
		"path":       e.Path,
		"request_id": e.RequestID,
		"message":    e.Message,
		"change":     e.Change,
	} {
		if v != "" {
			m[k] = v
		}
	}
	if len(e.Params) > 0 {
		m["params"] = e.Params
	}
	if e.Status != nil {
		m["status"] = *e.Status
	}
	return m
}
