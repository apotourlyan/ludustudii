package domain

import (
	"errors"

	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
)

// MaxBodyBytes is the largest body a batch of client error reports may have:
// 64 KiB, well below the server-wide limit, since anyone may send one.
const MaxBodyBytes = 64 << 10

// Limits of a batch of client error reports (ADR 0057). Lengths count
// runes, as the spec's maxLength counts code points.
const (
	MinReports          = 1
	MaxReports          = 10
	MessageMaxLength    = 1000
	StackMaxLength      = 10000
	RouteMaxLength      = 200
	AppVersionMaxLength = 64
	MinCount            = 1
	MaxCount            = 1000
	MinStatus           = 100
	MaxStatus           = 599
	CodeMaxLength       = 64
	MaxTrailEntries     = 30
	MaxParams           = 10
	ParamKeyMaxLength   = 64
	ParamMaxLength      = 200
	MethodMaxLength     = 16
	PathMaxLength       = 200
	NoticeMaxLength     = 300
)

// The values of a report's kind, a trail entry's kind, a session change, who
// said that the session ended, and what happened to the event stream.
var (
	ReportKinds       = []string{"uncaught", "rejection", "route", "server", "contract", "query", "mutation"}
	TrailKinds        = []string{"navigation", "response", "notification", "session", "stream"}
	SessionChanges    = []string{"logged_in", "logged_out", "ended", "other_tab_renewed", "other_tab_changed_user"}
	SessionEndSources = []string{"api_request", "event_stream", "other_tab"}
	StreamStates      = []string{"opened", "reconnecting", "refused", "reopened"}
)

// ErrInvalidParamKey reports a trail param key that isn't a route param
// name.
var ErrInvalidParamKey = errors.New("is not a valid param name")

// ErrInvalidRequestID reports a request ID that the X-Request-Id header
// wouldn't carry (httpkit.ValidRequestID).
var ErrInvalidRequestID = errors.New("is not a valid request id")

// Each rule below checks one kind of value wherever a report has it, and
// reports its failure as a *validator.FieldError for field.

// ValidateReportKind checks that val is one of ReportKinds.
func ValidateReportKind(field, val string) error {
	return validator.OneOf(field, val, ReportKinds)
}

// ValidateTrailKind checks that val is one of TrailKinds.
func ValidateTrailKind(field, val string) error {
	return validator.OneOf(field, val, TrailKinds)
}

// ValidateMessage checks that a report's message has at most
// MessageMaxLength runes. It may be empty.
func ValidateMessage(field, val string) error {
	return validator.MaxLength(field, val, MessageMaxLength)
}

// ValidateStack checks that a stack trace has at most StackMaxLength runes.
func ValidateStack(field, val string) error {
	return validator.MaxLength(field, val, StackMaxLength)
}

// ValidateRoute checks that a route pattern, a report's or a trail entry's,
// has at most RouteMaxLength runes.
func ValidateRoute(field, val string) error {
	return validator.MaxLength(field, val, RouteMaxLength)
}

// ValidateAppVersion checks that an app version is present and at most
// AppVersionMaxLength runes, reporting only the first failure.
func ValidateAppVersion(field, val string) error {
	return validator.First(field, val,
		validator.Required, validator.MaxLengthOf(AppVersionMaxLength))
}

// ValidateCount checks that how many times a report's failure happened is
// from MinCount to MaxCount.
func ValidateCount(field string, val int) error {
	return validator.IntRange(field, val, MinCount, MaxCount)
}

// ValidateStatus checks that an HTTP status is from MinStatus to MaxStatus.
func ValidateStatus(field string, val int) error {
	return validator.IntRange(field, val, MinStatus, MaxStatus)
}

// ValidateCode checks that an API error code has at most CodeMaxLength
// runes.
func ValidateCode(field, val string) error {
	return validator.MaxLength(field, val, CodeMaxLength)
}

// ValidateMethod checks that an HTTP method has at most MethodMaxLength
// runes.
func ValidateMethod(field, val string) error {
	return validator.MaxLength(field, val, MethodMaxLength)
}

// ValidatePath checks that a request path has at most PathMaxLength runes.
func ValidatePath(field, val string) error {
	return validator.MaxLength(field, val, PathMaxLength)
}

// ValidateNotice checks that a notification's text has at most
// NoticeMaxLength runes.
func ValidateNotice(field, val string) error {
	return validator.MaxLength(field, val, NoticeMaxLength)
}

// ValidateSessionChange checks that val is one of SessionChanges.
func ValidateSessionChange(field, val string) error {
	return validator.OneOf(field, val, SessionChanges)
}

// ValidateSessionEndSource checks that val is one of SessionEndSources.
func ValidateSessionEndSource(field, val string) error {
	return validator.OneOf(field, val, SessionEndSources)
}

// ValidateStreamState checks that val is one of StreamStates.
func ValidateStreamState(field, val string) error {
	return validator.OneOf(field, val, StreamStates)
}

// ValidateParamKey checks that key, a key of the params named field, has
// at most ParamKeyMaxLength runes and then that it is a route param name
// (validParamKey), reporting validator.CodeInvalidFormat wrapping
// ErrInvalidParamKey. It reports only the first failure.
func ValidateParamKey(field, key string) error {
	return validator.First(field, key,
		validator.MaxLengthOf(ParamKeyMaxLength),
		validator.SatisfiesOf(validParamKey, validator.CodeInvalidFormat, ErrInvalidParamKey),
	)
}

// validParamKey reports whether key is a route param name: an ASCII
// letter or underscore, then ASCII letters, digits or underscores, such as
// id or TanStack Router's _splat.
func validParamKey(key string) bool {
	if key == "" {
		return false
	}
	for i, r := range key {
		letter := r == '_' || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z')
		if !letter && (i == 0 || r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// ValidateParamValue checks that a route param's value has at most
// ParamMaxLength runes.
func ValidateParamValue(field, val string) error {
	return validator.MaxLength(field, val, ParamMaxLength)
}

// ValidateRequestID checks that val is a request ID that the X-Request-Id
// header would carry (httpkit.ValidRequestID), reporting
// validator.CodeInvalidFormat wrapping ErrInvalidRequestID.
func ValidateRequestID(field, val string) error {
	return validator.Satisfies(field, val, httpkit.ValidRequestID,
		validator.CodeInvalidFormat, ErrInvalidRequestID)
}
