package clienterrors

import (
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry/domain"
)

// validateReports checks that the batch has domain.MinReports to
// domain.MaxReports reports, and then each report, named by its index such
// as reports[2], with the rule check returns for it. It returns at most
// validator.DefaultMaxErrors field errors, joined. validate passes
// validateReport as check; a test passes one that counts the reports and
// the checks run.
func validateReports(reports []report, check func(field string, rep report) validator.Rule) error {
	return validator.Validate(validator.DefaultMaxErrors, validator.Slice("reports", reports, validator.Bounds{
		Min: domain.MinReports,
		Max: domain.MaxReports,
	}, check))
}

// validateReport returns the rule for the report named field: its own
// fields in their order, then its failed request, when it has one, and its
// trail, each entry checked by validateTrailEntry.
func validateReport(field string, rep report) validator.Rule {
	f := func(name string) string { return field + "." + name }
	return validator.All(
		validator.Field(f("kind"), rep.Kind, domain.ValidateReportKind),
		validator.Field(f("message"), rep.Message, domain.ValidateMessage),
		validator.Field(f("stack"), rep.Stack, domain.ValidateStack),
		validator.Field(f("occurred_at"), rep.OccurredAt, validator.RequiredTime),
		validator.Field(f("route"), rep.Route, domain.ValidateRoute),
		validator.Field(f("app_load_id"), rep.AppLoadID, validator.UUID),
		validator.Field(f("app_version"), rep.AppVersion, domain.ValidateAppVersion),
		validator.Field(f("count"), rep.Count, domain.ValidateCount),
		validator.PointerOrNil(f("failed_request"), rep.FailedRequest, validateFailedRequest),
		validator.Slice(f("trail"), rep.Trail, validator.Bounds{Max: domain.MaxTrailEntries}, validateTrailEntry),
	)
}

// validateFailedRequest returns the rule for the failed request named
// field: its status, its code, and its request_id when it has one.
func validateFailedRequest(field string, fr failedRequest) validator.Rule {
	f := func(name string) string { return field + "." + name }
	return validator.All(
		validator.Field(f("status"), fr.Status, domain.ValidateStatus),
		validator.Field(f("code"), fr.Code, domain.ValidateCode),
		validator.Field(f("request_id"), fr.RequestID, validator.OrEmpty(domain.ValidateRequestID)),
	)
}

// validateTrailEntry returns the rule for the trail entry named field: its
// fields in their order, params among them, each key checked with
// domain.ValidateParamKey and each value with validateParam. status,
// request_id and change are optional and checked only when present.
func validateTrailEntry(field string, entry trailEntry) validator.Rule {
	f := func(name string) string { return field + "." + name }
	return validator.All(
		validator.Field(f("at"), entry.At, validator.RequiredTime),
		validator.Field(f("kind"), entry.Kind, domain.ValidateTrailKind),
		validator.Field(f("route"), entry.Route, domain.ValidateRoute),
		validator.Map(f("params"), entry.Params, validator.Bounds{Max: domain.MaxParams},
			domain.ValidateParamKey, validateParam),
		validator.Field(f("method"), entry.Method, domain.ValidateMethod),
		validator.Field(f("path"), entry.Path, domain.ValidatePath),
		validator.Field(f("status"), entry.Status, validator.OrNil(domain.ValidateStatus)),
		validator.Field(f("request_id"), entry.RequestID, validator.OrEmpty(domain.ValidateRequestID)),
		validator.Field(f("message"), entry.Message, domain.ValidateNotice),
		validator.Field(f("change"), entry.Change, validator.OrNil(domain.ValidateSessionChange)),
	)
}

// validateParam returns the rule for the param value named field, such as
// params.id. Its key is checked by domain.ValidateParamKey.
func validateParam(field, val string) validator.Rule {
	return validator.Field(field, val, domain.ValidateParamValue)
}
