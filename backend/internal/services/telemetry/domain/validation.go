package domain

import (
	"errors"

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

// The values of a report's kind, a trail entry's kind and a session change.
var (
	ReportKinds    = []string{"uncaught", "rejection", "route", "server", "contract"}
	TrailKinds     = []string{"navigation", "response", "notification", "session"}
	SessionChanges = []string{"ended", "changed"}
)

// ValidParamKey reports whether key is a route param name: an ASCII
// letter or underscore, then ASCII letters, digits or underscores, such as
// id or TanStack Router's _splat.
func ValidParamKey(key string) bool {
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

// ValidateParamKey checks that key, a key of the params named field, is a
// route param name (ValidParamKey). It reports validator.CodeInvalidFormat
// wrapping ErrInvalidParamKey.
func ValidateParamKey(field, key string) error {
	return validator.Satisfies(field, key, ValidParamKey,
		validator.CodeInvalidFormat, ErrInvalidParamKey)
}

// ErrInvalidParamKey reports a trail param key that isn't a route param
// name (ValidParamKey).
var ErrInvalidParamKey = errors.New("is not a valid param name")

// ErrInvalidRequestID reports a request ID that the X-Request-Id header
// wouldn't carry (httpkit.ValidRequestID).
var ErrInvalidRequestID = errors.New("is not a valid request id")
