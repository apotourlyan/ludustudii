package domain

import (
	"errors"

	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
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

// ErrInvalidRequestID reports a request ID that the X-Request-Id header
// wouldn't carry.
var ErrInvalidRequestID = errors.New("is not a valid request id")

// ValidOptionalRequestID reports whether val is empty or a request ID as the
// X-Request-Id header carries it (httpkit.ValidRequestID).
func ValidOptionalRequestID(val string) bool {
	return val == "" || httpkit.ValidRequestID(val)
}
