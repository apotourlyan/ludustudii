// Package httpkit provides error-returning HTTP handlers, responses and
// middleware.
package httpkit

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/apotourlyan/ludustudii/internal/kit/erresp"
)

// HandlerFunc handles a request and returns errors for the central error
// handler.
type HandlerFunc func(http.ResponseWriter, *http.Request) error

// ErrorHandler reports an unhandled request error.
type ErrorHandler func(http.ResponseWriter, *http.Request, error)

// AsHandler returns h as an http.Handler: an error h returns goes to
// onError.
func AsHandler(h HandlerFunc, onError ErrorHandler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			onError(w, r, err)
		}
	})
}

// StatusError carries a public HTTP status and response body, plus an optional
// underlying cause that is logged without exposing it to clients. Header holds
// response headers the error handler sends with it, such as Retry-After.
// Use the constructors or shared sentinels to build status errors, and never
// change a sentinel's Header.
type StatusError struct {
	Code     int
	Err      error
	Response erresp.ErrorResponse
	Header   http.Header
}

func (e *StatusError) Error() string {
	if e.Err != nil {
		return http.StatusText(e.Code) + ": " + e.Err.Error()
	}
	return http.StatusText(e.Code)
}

// Unwrap returns the underlying error.
func (e *StatusError) Unwrap() error { return e.Err }

// Shared errors carry their HTTP statuses and response bodies.
var (
	ErrAlreadyLoggedIn      = &StatusError{Code: http.StatusForbidden, Response: erresp.AlreadyLoggedIn()}
	ErrCrossOriginRequest   = &StatusError{Code: http.StatusForbidden, Response: erresp.CrossOriginRequest()}
	ErrInvalidCredentials   = &StatusError{Code: http.StatusUnauthorized, Response: erresp.InvalidCredentials()}
	ErrNotFound             = &StatusError{Code: http.StatusNotFound, Response: erresp.NotFound()}
	ErrMethodNotAllowed     = &StatusError{Code: http.StatusMethodNotAllowed, Response: erresp.MethodNotAllowed()}
	ErrPayloadTooLarge      = &StatusError{Code: http.StatusRequestEntityTooLarge, Response: erresp.PayloadTooLarge()}
	ErrUnsupportedMediaType = &StatusError{Code: http.StatusUnsupportedMediaType, Response: erresp.UnsupportedMediaType()}
	ErrUnexpected           = &StatusError{Code: http.StatusInternalServerError, Response: erresp.Unexpected()}

	// ErrUnauthenticated is sent without WWW-Authenticate, because cookie
	// sessions have no registered scheme (ADR 0047).
	ErrUnauthenticated = &StatusError{Code: http.StatusUnauthorized, Response: erresp.Unauthenticated()}

	// ErrServerBusy is sent without Retry-After: the server's capacity frees
	// when one of its streams ends, not after a time (ADR 0065).
	ErrServerBusy = &StatusError{Code: http.StatusServiceUnavailable, Response: erresp.ServerBusy()}

	// ErrTooManyStreams is sent without Retry-After: a place frees when one
	// of the user's streams ends, not after a time (ADR 0065).
	ErrTooManyStreams = &StatusError{Code: http.StatusTooManyRequests, Response: erresp.TooManyStreams()}
)

// StatusCode returns the status carried by err, or zero for an untyped error.
func StatusCode(err error) int {
	if status, ok := errors.AsType[*StatusError](err); ok {
		return status.Code
	}
	return 0
}

// JSON writes a JSON response with a trailing newline. Invalid UTF-8 in a
// string is written as U+FFFD, as encoding/json v1 did, rather than failing
// after the status is sent.
func JSON(w http.ResponseWriter, status int, value any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	return json.MarshalEncode(jsontext.NewEncoder(w), value,
		jsontext.AllowInvalidUTF8(true))
}

// NoContent writes status without a response body.
func NoContent(w http.ResponseWriter, status int) error {
	w.WriteHeader(status)
	return nil
}

// Text writes a UTF-8 plain-text response.
func Text(w http.ResponseWriter, status int, value string) error {
	w.Header().Set("Content-Type", "text/plain; charset=UTF-8")
	w.WriteHeader(status)
	_, err := io.WriteString(w, value)
	return err
}

// BindJSON binds only the JSON body, ignoring query and path values. A known
// empty body leaves target unchanged; other bodies require application/json
// (case-insensitive, parameters ignored). Malformed JSON, unknown fields,
// keys that match a field only by case, duplicate keys and trailing JSON
// return 400; oversized input returns 413.
func BindJSON(r *http.Request, target any) error {
	if r.ContentLength == 0 {
		return nil
	}
	base, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";")
	if !strings.EqualFold(strings.TrimSpace(base), "application/json") {
		return ErrUnsupportedMediaType
	}
	data, err := io.ReadAll(r.Body)
	if err == nil {
		// Keys match fields by exact name, where encoding/json v1 ignored
		// case. Invalid UTF-8 binds as U+FFFD, as with v1, so validation,
		// not binding, reports it.
		err = json.Unmarshal(data, target,
			json.RejectUnknownMembers(true),
			jsontext.AllowInvalidUTF8(true))
	}
	if err != nil {
		if mbe, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return fmt.Errorf("body exceeds %d-byte limit: %w: %w", mbe.Limit, ErrPayloadTooLarge, err)
		}
		return &StatusError{Code: http.StatusBadRequest, Err: err, Response: erresp.Binding()}
	}
	return nil
}
