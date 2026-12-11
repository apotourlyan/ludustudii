package clienterrors

import (
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry/domain"
)

// validateReports is validate with each report checked by the rule check
// returns for it: validateReport, or in tests a function that counts the
// reports checked.
func validateReports(reports []report, check func(field string, rep report) validator.Rule) error {
	return validator.Validate(validator.DefaultMaxErrors, validator.Items("reports", reports, validator.Bounds{
		Min: domain.MinReports,
		Max: domain.MaxReports,
	}, check))
}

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

func validateFailedRequest(field string, fr failedRequest) validator.Rule {
	f := func(name string) string { return field + "." + name }
	return validator.Checks(
		validator.IntRange(f("status"), fr.Status, domain.MinStatus, domain.MaxStatus),
		validator.MaxLength(f("code"), fr.Code, domain.CodeMaxLength),
		validator.EmptyOrSatisfies(f("request_id"), fr.RequestID, httpkit.ValidRequestID,
			validator.CodeInvalidFormat, domain.ErrInvalidRequestID),
	)
}

// validateTrailEntry checks entry's fields in their order, except params,
// which it checks last, after the entry's own fields.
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
			validator.EmptyOrOneOf(f("change"), entry.Change, domain.SessionChanges),
		),
		validator.Properties(f("params"), entry.Params, validator.Bounds{Max: domain.MaxParams}, nil, validateParam),
	)
}

func validateParam(field, val string) validator.Rule {
	return validator.Checks(validator.MaxLength(field, val, domain.ParamMaxLength))
}
