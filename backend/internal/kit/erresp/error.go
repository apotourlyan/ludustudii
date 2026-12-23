// Package erresp defines the JSON body of API error responses.
package erresp

import (
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
)

// Machine-readable error codes sent in ErrorResponse.Code.
const (
	CodeAlreadyLoggedIn      = "already_logged_in"
	CodeBinding              = "bind_error"
	CodeCrossOriginRequest   = "cross_origin_request"
	CodeInvalidCredentials   = "invalid_credentials" // #nosec G101 -- An error code, not a credential.
	CodeMethodNotAllowed     = "method_not_allowed"
	CodeNotFound             = "not_found"
	CodePayloadTooLarge      = "payload_too_large"
	CodeTooManyRequests      = "too_many_requests"
	CodeTooManyStreams       = "too_many_streams"
	CodeServerBusy           = "server_busy"
	CodeUnauthenticated      = "unauthenticated"
	CodeUnexpected           = "unexpected_error"
	CodeValidation           = "validation_error"
	CodeUnsupportedMediaType = "unsupported_media_type"
)

// ErrorResponse is the JSON body of every API error response. Errors lists
// the per-field failures of a validation error and is omitted otherwise.
type ErrorResponse struct {
	Code   string                  `json:"code"`
	Errors []*validator.FieldError `json:"errors,omitempty"`
}

// New returns an ErrorResponse with the given code. Prefer the named
// constructors for the codes this package defines.
func New(code string) ErrorResponse {
	return ErrorResponse{
		Code: code,
	}
}

// AlreadyLoggedIn returns the response for a request that only a visitor who
// isn't logged in can make, such as a registration, and that carries a valid
// session.
func AlreadyLoggedIn() ErrorResponse {
	return ErrorResponse{
		Code: CodeAlreadyLoggedIn,
	}
}

// Binding returns the response for a request body that could not be decoded.
func Binding() ErrorResponse {
	return ErrorResponse{
		Code: CodeBinding,
	}
}

// CrossOriginRequest returns the response for an unsafe request that another
// origin sent.
func CrossOriginRequest() ErrorResponse {
	return ErrorResponse{
		Code: CodeCrossOriginRequest,
	}
}

// InvalidCredentials returns the response for a failed login, whatever the
// reason: an unknown email and a wrong password get the same one.
func InvalidCredentials() ErrorResponse {
	return ErrorResponse{
		Code: CodeInvalidCredentials,
	}
}

// MethodNotAllowed returns the response for a method the route does not
// support.
func MethodNotAllowed() ErrorResponse {
	return ErrorResponse{
		Code: CodeMethodNotAllowed,
	}
}

// NotFound returns the response for a route or resource that does not exist.
func NotFound() ErrorResponse {
	return ErrorResponse{
		Code: CodeNotFound,
	}
}

// PayloadTooLarge returns the response for a request body over the size limit.
func PayloadTooLarge() ErrorResponse {
	return ErrorResponse{
		Code: CodePayloadTooLarge,
	}
}

// ServerBusy returns the response for a request the server has no capacity
// for, such as an event stream over the server's limit of open streams.
func ServerBusy() ErrorResponse {
	return ErrorResponse{
		Code: CodeServerBusy,
	}
}

// TooManyRequests returns the response for a request over a rate limit.
func TooManyRequests() ErrorResponse {
	return ErrorResponse{
		Code: CodeTooManyRequests,
	}
}

// TooManyStreams returns the response for an event stream that would go
// over the user's limit of open streams.
func TooManyStreams() ErrorResponse {
	return ErrorResponse{
		Code: CodeTooManyStreams,
	}
}

// Unauthenticated returns the response for a request that needs a session
// and carries none that is valid.
func Unauthenticated() ErrorResponse {
	return ErrorResponse{
		Code: CodeUnauthenticated,
	}
}

// UnsupportedMediaType returns the response for a request body whose
// Content-Type the endpoint does not accept.
func UnsupportedMediaType() ErrorResponse {
	return ErrorResponse{
		Code: CodeUnsupportedMediaType,
	}
}

// Unexpected returns the response for a server-side failure; it carries no
// details.
func Unexpected() ErrorResponse {
	return ErrorResponse{
		Code: CodeUnexpected,
	}
}

// Validation returns a validation error response listing every
// *validator.FieldError found in err's tree, in depth-first order
// (validator.FieldErrors). Errors of other types are skipped.
func Validation(err error) ErrorResponse {
	return ErrorResponse{
		Code:   CodeValidation,
		Errors: validator.FieldErrors(err),
	}
}
