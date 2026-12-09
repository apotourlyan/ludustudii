package domain

import (
	"errors"
	"fmt"
	"slices"

	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/google/uuid"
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
	ParamMaxLength      = 200
	MethodMaxLength     = 16
	PathMaxLength       = 200
	NoticeMaxLength     = 300
)

// The values of a report's kind, a trail entry's kind and a session change.
var (
	ReportKinds    = []string{"uncaught", "rejection", "route", "server", "contract"}
	TrailKinds     = []string{"navigation", "response", "notification", "session"}
	SessionChanges = []string{"ended", "changed"}
)

// Errors that the checks below wrap in a *validator.FieldError.
var (
	ErrNotAllowed       = errors.New("is not an allowed value")
	ErrInvalidUUID      = errors.New("is not a canonical uuid")
	ErrInvalidRequestID = errors.New("is not a valid request id")
)

// ValidateOneOf checks that val is one of allowed, reporting
// validator.CodeInvalidFormat for field otherwise.
func ValidateOneOf(field, val string, allowed []string) error {
	if !slices.Contains(allowed, val) {
		return validator.NewFieldError(field, validator.CodeInvalidFormat,
			fmt.Errorf("%q: %w", field, ErrNotAllowed))
	}
	return nil
}

// ValidateUUID checks that val is a UUID of any version in canonical form,
// lowercase and hyphenated, reporting validator.CodeInvalidFormat for field
// otherwise.
func ValidateUUID(field, val string) error {
	id, err := uuid.Parse(val)
	if err != nil || id.String() != val {
		return validator.NewFieldError(field, validator.CodeInvalidFormat,
			fmt.Errorf("%q: %w", field, ErrInvalidUUID))
	}
	return nil
}

// ValidateRequestID checks that val, when not empty, is a request ID as the
// X-Request-Id header carries it (httpkit.ValidRequestID), reporting
// validator.CodeInvalidFormat for field otherwise.
func ValidateRequestID(field, val string) error {
	if val != "" && !httpkit.ValidRequestID(val) {
		return validator.NewFieldError(field, validator.CodeInvalidFormat,
			fmt.Errorf("%q: %w", field, ErrInvalidRequestID))
	}
	return nil
}
