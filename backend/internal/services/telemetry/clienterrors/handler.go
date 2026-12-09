// Package clienterrors implements client app error reports: logging the
// failures the client app sends (ADR 0057).
package clienterrors

import (
	"errors"
	"fmt"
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

type limiter interface {
	Allow(r *http.Request, now time.Time) (bool, time.Duration)
}

// Handler serves the POST /api/client-errors endpoint.
type Handler struct {
	log    *slog.Logger
	limits limiter
	now    func() time.Time
}

// NewHandler returns a Handler that writes reports to log and limits the
// requests that send them by l, on the system clock.
func NewHandler(log *slog.Logger, l limiter) *Handler {
	return &Handler{log: log, limits: l, now: time.Now}
}

// Handle logs a batch of client error reports. First, before reading the
// body, it counts the request against the limits (see Limits.Allow), and
// past one returns 429 too_many_requests with Retry-After, logging nothing.
// Every request counts, malformed ones too, since the limits bound load as
// much as records.
//
// It then reads at most domain.MaxBodyBytes of JSON body, past which it
// returns 413 payload_too_large, and binds it strictly: unknown fields at
// any depth are a binding error (400), and an unsupported Content-Type is
// 415. It checks every field against its limits (400 validation_error,
// naming a field by its path, such as reports[0].trail[2].message), and
// logs nothing unless the whole batch is valid. Fields are logged as sent:
// they aren't canonicalized, since they describe a failure rather than
// being stored for users.
//
// Each report becomes one record at error level with the message "client
// error" and the report's fields under a client group, with their JSON
// names; absent optional fields are left out. The record is written with
// the request's context, so it carries the request's ID and, when it has a
// session, its user_id and session_id (ADR 0056); a report never names a
// user. It answers 202 without a body. Errors are returned for the router's
// error handler to report.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request) error {
	if ok, wait := h.limits.Allow(r, h.now()); !ok {
		return httpkit.TooManyRequests(wait)
	}

	if r.ContentLength > domain.MaxBodyBytes {
		return httpkit.ErrPayloadTooLarge
	}
	r.Body = http.MaxBytesReader(w, r.Body, domain.MaxBodyBytes)

	var req request
	if err := httpkit.BindJSON(r, &req); err != nil {
		return err
	}
	if err := validate(req); err != nil {
		return httpkit.Validation(err)
	}

	ctx := r.Context()
	for _, rep := range req.Reports {
		h.log.LogAttrs(ctx, slog.LevelError, "client error", slog.Attr{Key: "client", Value: rep.logValue()})
	}
	return httpkit.NoContent(w, http.StatusAccepted)
}

// validate checks every field of req against its limits, returning every
// failure joined.
func validate(req request) error {
	n := len(req.Reports)
	if n < domain.MinReports {
		return validator.NewFieldError("reports", validator.CodeRequired,
			fmt.Errorf(`"reports": %w`, validator.ErrRequired))
	}
	errs := []error{maxItems("reports", n, domain.MaxReports)}
	for i, rep := range req.Reports {
		errs = append(errs, validateReport(fmt.Sprintf("reports[%d]", i), rep))
	}
	return errors.Join(errs...)
}

func validateReport(field string, rep report) error {
	f := func(name string) string { return field + "." + name }
	errs := []error{
		domain.ValidateOneOf(f("kind"), rep.Kind, domain.ReportKinds),
		validator.MaxLength(f("message"), rep.Message, domain.MessageMaxLength),
		validator.MaxLength(f("stack"), rep.Stack, domain.StackMaxLength),
		requiredTime(f("occurred_at"), rep.OccurredAt),
		validator.MaxLength(f("route"), rep.Route, domain.RouteMaxLength),
		domain.ValidateUUID(f("app_load_id"), rep.AppLoadID),
		validateAppVersion(f("app_version"), rep.AppVersion),
		validator.IntRange(f("count"), rep.Count, domain.MinCount, domain.MaxCount),
		maxItems(f("trail"), len(rep.Trail), domain.MaxTrailEntries),
	}
	if fr := rep.FailedRequest; fr != nil {
		errs = append(errs,
			validator.IntRange(f("failed_request.status"), fr.Status, domain.MinStatus, domain.MaxStatus),
			validator.MaxLength(f("failed_request.code"), fr.Code, domain.CodeMaxLength),
			domain.ValidateRequestID(f("failed_request.request_id"), fr.RequestID),
		)
	}
	for i, e := range rep.Trail {
		errs = append(errs, validateTrailEntry(fmt.Sprintf("%s.trail[%d]", field, i), e))
	}
	return errors.Join(errs...)
}

func validateTrailEntry(field string, e trailEntry) error {
	f := func(name string) string { return field + "." + name }
	errs := []error{
		requiredTime(f("at"), e.At),
		domain.ValidateOneOf(f("kind"), e.Kind, domain.TrailKinds),
		validator.MaxLength(f("route"), e.Route, domain.RouteMaxLength),
		maxItems(f("params"), len(e.Params), domain.MaxParams),
		validator.MaxLength(f("method"), e.Method, domain.MethodMaxLength),
		validator.MaxLength(f("path"), e.Path, domain.PathMaxLength),
		domain.ValidateRequestID(f("request_id"), e.RequestID),
		validator.MaxLength(f("message"), e.Message, domain.NoticeMaxLength),
	}
	for name, val := range e.Params {
		errs = append(errs, validator.MaxLength(f("params."+name), val, domain.ParamMaxLength))
	}
	if e.Status != nil {
		errs = append(errs, validator.IntRange(f("status"), *e.Status, domain.MinStatus, domain.MaxStatus))
	}
	if e.Change != "" {
		errs = append(errs, domain.ValidateOneOf(f("change"), e.Change, domain.SessionChanges))
	}
	return errors.Join(errs...)
}

func validateAppVersion(field, val string) error {
	if err := validator.Required(field, val); err != nil {
		return err
	}
	return validator.MaxLength(field, val, domain.AppVersionMaxLength)
}

// requiredTime reports validator.CodeRequired for field when t is the zero
// time, as an absent or null timestamp binds.
func requiredTime(field string, t time.Time) error {
	if t.IsZero() {
		return validator.NewFieldError(field, validator.CodeRequired,
			fmt.Errorf("%q: %w", field, validator.ErrRequired))
	}
	return nil
}

// maxItems reports validator.CodeMaxLength for field when a list or map of
// n items has more than max.
func maxItems(field string, n, max int) error {
	if n > max {
		return validator.NewFieldError(field, validator.CodeMaxLength,
			fmt.Errorf("%q %d/%d: %w", field, n, max, validator.ErrMaxLength))
	}
	return nil
}

// logValue returns the report's fields as a group with their JSON names,
// leaving out the optional ones it doesn't have. The trail is a list of
// objects, each with only the fields its entry has.
func (rep report) logValue() slog.Value {
	attrs := []slog.Attr{
		slog.String("kind", rep.Kind),
		slog.String("message", rep.Message),
	}
	if rep.Stack != "" {
		attrs = append(attrs, slog.String("stack", rep.Stack))
	}
	attrs = append(attrs,
		slog.Time("occurred_at", rep.OccurredAt),
		slog.String("route", rep.Route),
		slog.String("app_load_id", rep.AppLoadID),
		slog.String("app_version", rep.AppVersion),
		slog.Int("count", rep.Count),
	)
	if fr := rep.FailedRequest; fr != nil {
		fa := []slog.Attr{slog.Int("status", fr.Status)}
		if fr.Code != "" {
			fa = append(fa, slog.String("code", fr.Code))
		}
		if fr.RequestID != "" {
			fa = append(fa, slog.String("request_id", fr.RequestID))
		}
		attrs = append(attrs, slog.Attr{Key: "failed_request", Value: slog.GroupValue(fa...)})
	}
	trail := make([]map[string]any, 0, len(rep.Trail))
	for _, e := range rep.Trail {
		trail = append(trail, e.logValue())
	}
	attrs = append(attrs, slog.Any("trail", trail))
	return slog.GroupValue(attrs...)
}

// logValue returns the entry's fields that it has, keyed by their JSON
// names. A map, unlike the entry, leaves out absent fields in both log
// formats.
func (e trailEntry) logValue() map[string]any {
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
