package clienterrors

import (
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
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
// trail, each entry checked by validateTrailEntry. app_version reports only
// its first failure, as a value that must be present and short.
func validateReport(field string, rep report) validator.Rule {
	f := func(name string) string { return field + "." + name }
	return validator.All(
		validator.Checks(
			validator.OneOf(f("kind"), rep.Kind, domain.ReportKinds),
			validator.MaxLength(f("message"), rep.Message, domain.MessageMaxLength),
			validator.MaxLength(f("stack"), rep.Stack, domain.StackMaxLength),
			validator.RequiredTime(f("occurred_at"), rep.OccurredAt),
			validator.MaxLength(f("route"), rep.Route, domain.RouteMaxLength),
			validator.UUID(f("app_load_id"), rep.AppLoadID),
			validator.First(
				validator.Required(f("app_version"), rep.AppVersion),
				validator.MaxLength(f("app_version"), rep.AppVersion, domain.AppVersionMaxLength),
			),
			validator.IntRange(f("count"), rep.Count, domain.MinCount, domain.MaxCount),
		),
		validator.NilOrPointer(f("failed_request"), rep.FailedRequest, validateFailedRequest),
		validator.Items(f("trail"), rep.Trail, validator.Bounds{Max: domain.MaxTrailEntries}, validateTrailEntry),
	)
}

// validateFailedRequest returns the rule for the failed request named
// field: its status in range, its code within its length, and its
// request_id, when it has one, a request ID httpkit.ValidRequestID
// accepts.
func validateFailedRequest(field string, fr failedRequest) validator.Rule {
	f := func(name string) string { return field + "." + name }
	return validator.Checks(
		validator.IntRange(f("status"), fr.Status, domain.MinStatus, domain.MaxStatus),
		validator.MaxLength(f("code"), fr.Code, domain.CodeMaxLength),
		validator.EmptyOrSatisfies(f("request_id"), fr.RequestID, httpkit.ValidRequestID,
			validator.CodeInvalidFormat, domain.ErrInvalidRequestID),
	)
}

// validateTrailEntry returns the rule for the trail entry named field: its
// fields in their order, except params, which it checks last, after the
// entry's own fields: each key with validateParamKey, and each value with
// validateParam. status, request_id and change are optional and checked
// only when present.
func validateTrailEntry(field string, entry trailEntry) validator.Rule {
	f := func(name string) string { return field + "." + name }
	return validator.All(
		validator.Checks(
			validator.RequiredTime(f("at"), entry.At),
			validator.OneOf(f("kind"), entry.Kind, domain.TrailKinds),
			validator.MaxLength(f("route"), entry.Route, domain.RouteMaxLength),
			validator.MaxLength(f("method"), entry.Method, domain.MethodMaxLength),
			validator.MaxLength(f("path"), entry.Path, domain.PathMaxLength),
			validator.NilOrIntRange(f("status"), entry.Status, domain.MinStatus, domain.MaxStatus),
			validator.EmptyOrSatisfies(f("request_id"), entry.RequestID, httpkit.ValidRequestID,
				validator.CodeInvalidFormat, domain.ErrInvalidRequestID),
			validator.MaxLength(f("message"), entry.Message, domain.NoticeMaxLength),
			validator.NilOrOneOf(f("change"), entry.Change, domain.SessionChanges),
		),
		validator.Properties(f("params"), entry.Params, validator.Bounds{Max: domain.MaxParams},
			validateParamKey, validateParam),
	)
}

// validateParamKey checks key, a key of the params named field: a route
// param name within its length. A key that fails is reported on the
// params themselves, as Properties does, so it never appears in a field's
// path, and its value isn't checked; only the first such key is reported.
func validateParamKey(field, key string) error {
	return validator.First(
		validator.MaxLength(field, key, domain.ParamKeyMaxLength),
		validator.Satisfies(field, key, domain.ValidParamKey,
			validator.CodeInvalidFormat, domain.ErrInvalidParamKey),
	)
}

// validateParam returns the rule for the param value named field, such as
// params.id: within its length. Its key is checked by validateParamKey.
func validateParam(field, val string) validator.Rule {
	return validator.Checks(validator.MaxLength(field, val, domain.ParamMaxLength))
}
