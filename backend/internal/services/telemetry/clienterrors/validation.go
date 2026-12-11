package clienterrors

import (
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry/domain"
)

// validateReports checks that the batch has domain.MinReports to
// domain.MaxReports reports, and then each report, named by its index such
// as reports[2], with the rule check returns for it. It returns at most
// validator.DefaultMaxErrors field errors, joined. validate passes
// validateReport as check; a test passes one that counts the reports
// checked.
func validateReports(reports []report, check func(field string, rep report) validator.Rule) error {
	return validator.Validate(validator.DefaultMaxErrors, validator.Items("reports", reports, validator.Bounds{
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
		validator.Checks(
			domain.ValidateReportKind(f("kind"), rep.Kind),
			domain.ValidateMessage(f("message"), rep.Message),
			domain.ValidateStack(f("stack"), rep.Stack),
			validator.RequiredTime(f("occurred_at"), rep.OccurredAt),
			domain.ValidateRoute(f("route"), rep.Route),
			validator.UUID(f("app_load_id"), rep.AppLoadID),
			domain.ValidateAppVersion(f("app_version"), rep.AppVersion),
			domain.ValidateCount(f("count"), rep.Count),
		),
		validator.NilOrPointer(f("failed_request"), rep.FailedRequest, validateFailedRequest),
		validator.Items(f("trail"), rep.Trail, validator.Bounds{Max: domain.MaxTrailEntries}, validateTrailEntry),
	)
}

// validateFailedRequest returns the rule for the failed request named
// field: its status, its code, and its request_id when it has one.
func validateFailedRequest(field string, fr failedRequest) validator.Rule {
	f := func(name string) string { return field + "." + name }
	return validator.Checks(
		domain.ValidateStatus(f("status"), fr.Status),
		domain.ValidateCode(f("code"), fr.Code),
		orEmpty(f("request_id"), fr.RequestID, domain.ValidateRequestID),
	)
}

// validateTrailEntry returns the rule for the trail entry named field: its
// fields in their order, params among them, each key checked with
// domain.ValidateParamKey and each value with validateParam. status,
// request_id and change are optional and checked only when present.
func validateTrailEntry(field string, entry trailEntry) validator.Rule {
	f := func(name string) string { return field + "." + name }
	return validator.All(
		validator.Checks(
			validator.RequiredTime(f("at"), entry.At),
			domain.ValidateTrailKind(f("kind"), entry.Kind),
			domain.ValidateRoute(f("route"), entry.Route),
		),
		validator.Properties(f("params"), entry.Params, validator.Bounds{Max: domain.MaxParams},
			domain.ValidateParamKey, validateParam),
		validator.Checks(
			domain.ValidateMethod(f("method"), entry.Method),
			domain.ValidatePath(f("path"), entry.Path),
			orNil(f("status"), entry.Status, domain.ValidateStatus),
			orEmpty(f("request_id"), entry.RequestID, domain.ValidateRequestID),
			domain.ValidateNotice(f("message"), entry.Message),
			orNil(f("change"), entry.Change, domain.ValidateSessionChange),
		),
	)
}

// validateParam returns the rule for the param value named field, such as
// params.id. Its key is checked by domain.ValidateParamKey.
func validateParam(field, val string) validator.Rule {
	return validator.Checks(domain.ValidateParamValue(field, val))
}

// orNil checks the value val points to with check, and accepts a nil val,
// an absent optional value, without calling check.
func orNil[T any](field string, val *T, check func(field string, val T) error) error {
	if val == nil {
		return nil
	}
	return check(field, *val)
}

// orEmpty checks val with check, and accepts an empty val, an absent
// optional string, without calling check.
func orEmpty(field, val string, check func(field, val string) error) error {
	if val == "" {
		return nil
	}
	return check(field, val)
}
