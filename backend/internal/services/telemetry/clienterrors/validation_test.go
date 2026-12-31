//go:build unit

package clienterrors

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry/domain"
)

// fullReport returns a report with every field, each valid, and one trail
// entry, fullEntry.
func fullReport() report {
	return report{
		Kind:            "server",
		Message:         "Request failed with status 500",
		Stack:           "Error: Request failed\n    at load (app.js:1:2)",
		OccurredAt:      time.Date(2026, 12, 9, 9, 30, 0, 0, time.UTC),
		Route:           "/library/cards/$id",
		StreamConnected: new(true),
		AppLoadID:       "3f2c8a4e-1b7d-4c2e-9a6f-0d5e7b8c9a1f",
		AppVersion:      "1.0.0",
		Count:           2,
		FailedRequest: &failedRequest{
			Status:    500,
			Code:      "unexpected_error",
			RequestID: "QZ6BTTX7VLPRDLXW3CJ7ZJQ5WI",
		},
		Trail: []trailEntry{fullEntry()},
	}
}

// fullEntry returns a trail entry with every field, each valid.
func fullEntry() trailEntry {
	return trailEntry{
		At:               time.Date(2026, 12, 9, 9, 29, 58, 0, time.UTC),
		Kind:             "response",
		Route:            "/library/cards/$id",
		Params:           map[string]string{"id": "019a0000-0000-7000-8000-000000000001"},
		Method:           "GET",
		Path:             "/api/library/cards/{id}",
		Status:           new(500),
		RequestID:        "QZ6BTTX7VLPRDLXW3CJ7ZJQ5WI",
		Message:          "Couldn't load the card.",
		SessionChange:    new("ended"),
		SessionEndSource: new("event_stream"),
		StreamState:      new("opened"),
	}
}

// over returns a string one rune over max.
func over(max int) string { return strings.Repeat("a", max+1) }

// reportsOf returns a request of n full reports.
func reportsOf(n int) request {
	reps := make([]report, n)
	for i := range reps {
		reps[i] = fullReport()
	}
	return request{Reports: reps}
}

// entriesOf returns n full trail entries.
func entriesOf(n int) []trailEntry {
	es := make([]trailEntry, n)
	for i := range es {
		es[i] = fullEntry()
	}
	return es
}

// paramsOf returns n valid params.
func paramsOf(n int) map[string]string {
	m := make(map[string]string, n)
	for i := range n {
		m[fmt.Sprintf("p%d", i)] = "x"
	}
	return m
}

// validateCase modifies a request of one full report: validate then
// accepts it, when field is empty, or refuses it with only code for field.
type validateCase struct {
	name   string
	modify func(req *request)
	field  string
	code   string
}

// onReport returns a modification of the request's first report.
func onReport(modify func(r *report)) func(*request) {
	return func(req *request) { modify(&req.Reports[0]) }
}

// onFailed returns a modification of the first report's failed request.
func onFailed(modify func(fr *failedRequest)) func(*request) {
	return func(req *request) { modify(req.Reports[0].FailedRequest) }
}

// onEntry returns a modification of the first report's first trail entry.
func onEntry(modify func(e *trailEntry)) func(*request) {
	return func(req *request) { modify(&req.Reports[0].Trail[0]) }
}

func runValidateCases(t *testing.T, cases []validateCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := reportsOf(1)
			tc.modify(&req)
			var want []string
			if tc.field != "" {
				want = []string{tc.field + ": " + tc.code}
			}
			assertErrors(t, validate(req), want)
		})
	}
}

// assertErrors fails the test unless err holds exactly the field errors
// want, each "field: code", in order.
func assertErrors(t *testing.T, err error, want []string) {
	t.Helper()
	var got []string
	for _, fe := range validator.FieldErrors(err) {
		got = append(got, fe.Field+": "+fe.Code)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("field errors:\ngot  %q\nwant %q", got, want)
	}
}

const (
	reportField = "reports[0]."
	entryField  = "reports[0].trail[0]."
)

// A full report is valid, and an invalid value of each field is refused
// alone, named by its path. Boundaries are the domain rules' tests.
func TestValidate_InvalidValues(t *testing.T) {
	t.Parallel()
	runValidateCases(t, []validateCase{
		{"every field", func(*request) {}, "", ""},
		{"kind", onReport(func(r *report) { r.Kind = "fatal" }), reportField + "kind", validator.CodeInvalidFormat},
		{"message", onReport(func(r *report) { r.Message = over(domain.MessageMaxLength) }), reportField + "message", validator.CodeMaxLength},
		{"stack", onReport(func(r *report) { r.Stack = over(domain.StackMaxLength) }), reportField + "stack", validator.CodeMaxLength},
		{"occurred_at", onReport(func(r *report) { r.OccurredAt = time.Time{} }), reportField + "occurred_at", validator.CodeRequired},
		{"route", onReport(func(r *report) { r.Route = over(domain.RouteMaxLength) }), reportField + "route", validator.CodeMaxLength},
		{"app_load_id", onReport(func(r *report) { r.AppLoadID = "3f2c8a4e1b7d4c2e9a6f0d5e7b8c9a1f" }), reportField + "app_load_id", validator.CodeInvalidFormat},
		{"app_version", onReport(func(r *report) { r.AppVersion = "" }), reportField + "app_version", validator.CodeRequired},
		{"count", onReport(func(r *report) { r.Count = 0 }), reportField + "count", validator.CodeOutOfRange},
		{"failed_request status", onFailed(func(fr *failedRequest) { fr.Status = 0 }), reportField + "failed_request.status", validator.CodeOutOfRange},
		{"failed_request code", onFailed(func(fr *failedRequest) { fr.Code = over(domain.CodeMaxLength) }), reportField + "failed_request.code", validator.CodeMaxLength},
		{"failed_request request_id", onFailed(func(fr *failedRequest) { fr.RequestID = "a/b" }), reportField + "failed_request.request_id", validator.CodeInvalidFormat},
		{"trail at", onEntry(func(e *trailEntry) { e.At = time.Time{} }), entryField + "at", validator.CodeRequired},
		{"trail kind", onEntry(func(e *trailEntry) { e.Kind = "click" }), entryField + "kind", validator.CodeInvalidFormat},
		{"trail route", onEntry(func(e *trailEntry) { e.Route = over(domain.RouteMaxLength) }), entryField + "route", validator.CodeMaxLength},
		{"trail param", onEntry(func(e *trailEntry) { e.Params = map[string]string{"id": over(domain.ParamMaxLength)} }), entryField + "params.id", validator.CodeMaxLength},
		{"trail method", onEntry(func(e *trailEntry) { e.Method = over(domain.MethodMaxLength) }), entryField + "method", validator.CodeMaxLength},
		{"trail path", onEntry(func(e *trailEntry) { e.Path = over(domain.PathMaxLength) }), entryField + "path", validator.CodeMaxLength},
		{"trail status", onEntry(func(e *trailEntry) { e.Status = new(600) }), entryField + "status", validator.CodeOutOfRange},
		{"trail request_id", onEntry(func(e *trailEntry) { e.RequestID = "a b" }), entryField + "request_id", validator.CodeInvalidFormat},
		{"trail message", onEntry(func(e *trailEntry) { e.Message = over(domain.NoticeMaxLength) }), entryField + "message", validator.CodeMaxLength},
		{"trail session_change", onEntry(func(e *trailEntry) { e.SessionChange = new("renewed") }), entryField + "session_change", validator.CodeInvalidFormat},
		{"trail session_end_source", onEntry(func(e *trailEntry) { e.SessionEndSource = new("timeout") }), entryField + "session_end_source", validator.CodeInvalidFormat},
		{"trail stream_state", onEntry(func(e *trailEntry) { e.StreamState = new("closed") }), entryField + "stream_state", validator.CodeInvalidFormat},
	})
}

// An optional field passes when absent and is checked when present, an
// empty session change, end source or stream state included: it isn't one of
// their values.
func TestValidate_OptionalFields(t *testing.T) {
	t.Parallel()
	runValidateCases(t, []validateCase{
		{"stack absent", onReport(func(r *report) { r.Stack = "" }), "", ""},
		{"stack invalid", onReport(func(r *report) { r.Stack = over(domain.StackMaxLength) }), reportField + "stack", validator.CodeMaxLength},
		{"failed_request absent", onReport(func(r *report) { r.FailedRequest = nil }), "", ""},
		{"failed_request invalid", onReport(func(r *report) { r.FailedRequest = &failedRequest{} }), reportField + "failed_request.status", validator.CodeOutOfRange},
		{"failed_request request_id absent", onFailed(func(fr *failedRequest) { fr.RequestID = "" }), "", ""},
		{"failed_request request_id invalid", onFailed(func(fr *failedRequest) { fr.RequestID = over(128) }), reportField + "failed_request.request_id", validator.CodeInvalidFormat},
		{"trail status absent", onEntry(func(e *trailEntry) { e.Status = nil }), "", ""},
		{"trail status zero", onEntry(func(e *trailEntry) { e.Status = new(0) }), entryField + "status", validator.CodeOutOfRange},
		{"trail request_id absent", onEntry(func(e *trailEntry) { e.RequestID = "" }), "", ""},
		{"trail request_id invalid", onEntry(func(e *trailEntry) { e.RequestID = "a/b" }), entryField + "request_id", validator.CodeInvalidFormat},
		{"trail session_change absent", onEntry(func(e *trailEntry) { e.SessionChange = nil }), "", ""},
		{"trail session_change empty", onEntry(func(e *trailEntry) { e.SessionChange = new("") }), entryField + "session_change", validator.CodeInvalidFormat},
		{"trail session_change invalid", onEntry(func(e *trailEntry) { e.SessionChange = new("renewed") }), entryField + "session_change", validator.CodeInvalidFormat},
		{"trail session_end_source absent", onEntry(func(e *trailEntry) { e.SessionEndSource = nil }), "", ""},
		{"trail session_end_source empty", onEntry(func(e *trailEntry) { e.SessionEndSource = new("") }), entryField + "session_end_source", validator.CodeInvalidFormat},
		{"trail session_end_source invalid", onEntry(func(e *trailEntry) { e.SessionEndSource = new("timeout") }), entryField + "session_end_source", validator.CodeInvalidFormat},
		{"trail stream_state absent", onEntry(func(e *trailEntry) { e.StreamState = nil }), "", ""},
		{"trail stream_state empty", onEntry(func(e *trailEntry) { e.StreamState = new("") }), entryField + "stream_state", validator.CodeInvalidFormat},
		{"trail stream_state invalid", onEntry(func(e *trailEntry) { e.StreamState = new("closed") }), entryField + "stream_state", validator.CodeInvalidFormat},
	})
}

// Lists and maps are checked for their count first, and a count out of
// range is their only error; a key that fails is reported on params, only
// the first, and its value isn't checked; entries are named by their
// index, in any report and trail entry.
func TestValidate_Shape(t *testing.T) {
	t.Parallel()
	invalidReports := func(n int) func(*request) {
		return func(req *request) {
			*req = reportsOf(n)
			for i := range req.Reports {
				req.Reports[i].Count = 0
			}
		}
	}
	runValidateCases(t, []validateCase{
		{"no reports", func(req *request) { req.Reports = nil }, "reports", validator.CodeMinLength},
		{"empty reports", func(req *request) { req.Reports = []report{} }, "reports", validator.CodeMinLength},
		{"most reports", func(req *request) { *req = reportsOf(domain.MaxReports) }, "", ""},
		{"too many reports", invalidReports(domain.MaxReports + 1), "reports", validator.CodeMaxLength},
		{"no trail", onReport(func(r *report) { r.Trail = nil }), "", ""},
		{"longest trail", onReport(func(r *report) { r.Trail = entriesOf(domain.MaxTrailEntries) }), "", ""},
		{"trail too long", onReport(func(r *report) {
			r.Trail = entriesOf(domain.MaxTrailEntries + 1)
			r.Trail[0].Kind = "click"
		}), reportField + "trail", validator.CodeMaxLength},
		{"no params", onEntry(func(e *trailEntry) { e.Params = nil }), "", ""},
		{"most params", onEntry(func(e *trailEntry) { e.Params = paramsOf(domain.MaxParams) }), "", ""},
		{"too many params", onEntry(func(e *trailEntry) {
			e.Params = paramsOf(domain.MaxParams + 1)
			e.Params["p0"] = over(domain.ParamMaxLength)
		}), entryField + "params", validator.CodeMaxLength},
		{"invalid key", onEntry(func(e *trailEntry) {
			e.Params = map[string]string{"card-id": over(domain.ParamMaxLength)}
		}), entryField + "params", validator.CodeInvalidFormat},
		{"invalid keys", onEntry(func(e *trailEntry) {
			e.Params = map[string]string{"1a": "x", "2b": "y", "3c": "z"}
		}), entryField + "params", validator.CodeInvalidFormat},
		{"later report", func(req *request) {
			*req = reportsOf(3)
			req.Reports[2].Count = 0
		}, "reports[2].count", validator.CodeOutOfRange},
		{"later trail entry", func(req *request) {
			*req = reportsOf(2)
			req.Reports[1].Trail = entriesOf(3)
			req.Reports[1].Trail[2].Kind = "click"
		}, "reports[1].trail[2].kind", validator.CodeInvalidFormat},
	})

	// A valid key's value is still checked beside a failing key.
	req := reportsOf(1)
	req.Reports[0].Trail[0].Params = map[string]string{"a": over(domain.ParamMaxLength), "b-c": "x", "d-e": "x"}
	assertErrors(t, validate(req), []string{entryField + "params.a: max_length", entryField + "params: invalid_format"})
}

// Validation stops at validator.DefaultMaxErrors: reports full of invalid
// fields and trail entries answer the first that many errors, in the order
// of the request's fields. They all come from the first report, whose 63
// errors fill the limit partway through its trail, at the at of entry 23.
func TestValidate_ErrorLimit(t *testing.T) {
	t.Parallel()
	req := reportsOf(domain.MaxReports)
	for i := range req.Reports {
		r := &req.Reports[i]
		r.Kind = "fatal"
		r.Count = 0
		r.FailedRequest = &failedRequest{}
		r.Trail = make([]trailEntry, domain.MaxTrailEntries) // no at, no kind
	}

	want := []string{reportField + "kind", reportField + "count", reportField + "failed_request.status"}
	for j := 0; len(want) < validator.DefaultMaxErrors; j++ {
		entry := fmt.Sprintf("reports[0].trail[%d].", j)
		want = append(want, entry+"at", entry+"kind")
	}
	want = want[:validator.DefaultMaxErrors]
	if last := want[len(want)-1]; last != "reports[0].trail[23].at" {
		t.Fatalf("test setup: the last error is %s, want reports[0].trail[23].at", last)
	}
	codes := map[string]string{"at": validator.CodeRequired, "count": validator.CodeOutOfRange, "status": validator.CodeOutOfRange}
	for i, f := range want {
		code, ok := codes[f[strings.LastIndex(f, ".")+1:]]
		if !ok {
			code = validator.CodeInvalidFormat
		}
		want[i] = f + ": " + code
	}
	assertErrors(t, validate(req), want)
}
