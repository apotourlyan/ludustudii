//go:build unit

package domain

import (
	"errors"
	"strings"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/validator"
)

// ruleCase is a value a rule accepts, when code is empty, or refuses with
// code, wrapping sentinel.
type ruleCase[T any] struct {
	name     string
	val      T
	code     string
	sentinel error
}

// checkRule runs each case through rule and fails the test unless the
// result matches it, naming the field it was given.
func checkRule[T any](t *testing.T, rule func(field string, val T) error, cases []ruleCase[T]) {
	t.Helper()
	const field = "reports[0].field"
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := rule(field, tc.val)
			if tc.code == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			fe, ok := errors.AsType[*validator.FieldError](err)
			if !ok || fe.Field != field || fe.Code != tc.code {
				t.Fatalf("error: got %v, want %s/%s", err, field, tc.code)
			}
			if !errors.Is(err, tc.sentinel) {
				t.Errorf("err: got %v, want %v", err, tc.sentinel)
			}
		})
	}
}

// long returns n runes, each multibyte, so lengths are checked in runes.
func long(n int) string { return strings.Repeat("é", n) }

// maxLengthCases are the cases of a rule that bounds a string's length to
// max runes.
func maxLengthCases(max int) []ruleCase[string] {
	return []ruleCase[string]{
		{name: "empty", val: ""},
		{name: "at max", val: long(max)},
		{name: "over max", val: long(max + 1), code: validator.CodeMaxLength, sentinel: validator.ErrMaxLength},
	}
}

// oneOfCases are the cases of a rule that accepts only allowed.
func oneOfCases(allowed []string) []ruleCase[string] {
	cases := []ruleCase[string]{
		{name: "unknown", val: "other", code: validator.CodeInvalidFormat, sentinel: validator.ErrNotAllowed},
		{name: "empty", val: "", code: validator.CodeInvalidFormat, sentinel: validator.ErrNotAllowed},
		{name: "another case", val: strings.ToUpper(allowed[0]), code: validator.CodeInvalidFormat, sentinel: validator.ErrNotAllowed},
	}
	for _, v := range allowed {
		cases = append(cases, ruleCase[string]{name: v, val: v})
	}
	return cases
}

// rangeCases are the cases of a rule that accepts min to max.
func rangeCases(min, max int) []ruleCase[int] {
	return []ruleCase[int]{
		{name: "zero", val: 0, code: validator.CodeOutOfRange, sentinel: validator.ErrOutOfRange},
		{name: "under min", val: min - 1, code: validator.CodeOutOfRange, sentinel: validator.ErrOutOfRange},
		{name: "at min", val: min},
		{name: "at max", val: max},
		{name: "over max", val: max + 1, code: validator.CodeOutOfRange, sentinel: validator.ErrOutOfRange},
	}
}

func TestValidateReportKind(t *testing.T) {
	t.Parallel()
	checkRule(t, ValidateReportKind, oneOfCases(ReportKinds))
}

func TestValidateTrailKind(t *testing.T) {
	t.Parallel()
	checkRule(t, ValidateTrailKind, oneOfCases(TrailKinds))
}

func TestValidateSessionChange(t *testing.T) {
	t.Parallel()
	checkRule(t, ValidateSessionChange, oneOfCases(SessionChanges))
}

func TestValidateSessionEndSource(t *testing.T) {
	t.Parallel()
	checkRule(t, ValidateSessionEndSource, oneOfCases(SessionEndSources))
}

func TestValidateStreamState(t *testing.T) {
	t.Parallel()
	checkRule(t, ValidateStreamState, oneOfCases(StreamStates))
}

func TestValidateMaxLengths(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		rule func(field, val string) error
		max  int
	}{
		{"message", ValidateMessage, MessageMaxLength},
		{"stack", ValidateStack, StackMaxLength},
		{"route", ValidateRoute, RouteMaxLength},
		{"code", ValidateCode, CodeMaxLength},
		{"method", ValidateMethod, MethodMaxLength},
		{"path", ValidatePath, PathMaxLength},
		{"notice", ValidateNotice, NoticeMaxLength},
		{"param value", ValidateParamValue, ParamMaxLength},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			checkRule(t, tc.rule, maxLengthCases(tc.max))
		})
	}
}

func TestValidateAppVersion(t *testing.T) {
	t.Parallel()
	checkRule(t, ValidateAppVersion, []ruleCase[string]{
		{name: "at min", val: "1"},
		{name: "at max", val: long(AppVersionMaxLength)},
		{name: "empty", val: "", code: validator.CodeRequired, sentinel: validator.ErrRequired},
		{name: "over max", val: long(AppVersionMaxLength + 1), code: validator.CodeMaxLength, sentinel: validator.ErrMaxLength},
	})
}

func TestValidateCount(t *testing.T) {
	t.Parallel()
	checkRule(t, ValidateCount, rangeCases(MinCount, MaxCount))
}

func TestValidateStatus(t *testing.T) {
	t.Parallel()
	checkRule(t, ValidateStatus, rangeCases(MinStatus, MaxStatus))
}

// A key over its length is reported as such, before its characters are
// checked; any other key that isn't a route param name is invalid.
func TestValidateParamKey(t *testing.T) {
	t.Parallel()
	checkRule(t, ValidateParamKey, []ruleCase[string]{
		{name: "lowercase", val: "id"},
		{name: "camel case", val: "cardId"},
		{name: "splat", val: "_splat"},
		{name: "underscore alone", val: "_"},
		{name: "one letter", val: "a"},
		{name: "digits after the first", val: "id2"},
		{name: "at max", val: "k" + strings.Repeat("_", ParamKeyMaxLength-1)},
		{name: "over max", val: "k" + strings.Repeat("_", ParamKeyMaxLength), code: validator.CodeMaxLength, sentinel: validator.ErrMaxLength},
		{name: "over max with invalid characters", val: strings.Repeat("-", ParamKeyMaxLength+1), code: validator.CodeMaxLength, sentinel: validator.ErrMaxLength},
		{name: "empty", val: "", code: validator.CodeInvalidFormat, sentinel: ErrInvalidParamKey},
		{name: "leading digit", val: "1id", code: validator.CodeInvalidFormat, sentinel: ErrInvalidParamKey},
		{name: "hyphen", val: "card-id", code: validator.CodeInvalidFormat, sentinel: ErrInvalidParamKey},
		{name: "dollar", val: "$id", code: validator.CodeInvalidFormat, sentinel: ErrInvalidParamKey},
		{name: "space", val: "card id", code: validator.CodeInvalidFormat, sentinel: ErrInvalidParamKey},
		{name: "non-ASCII letter", val: "clé", code: validator.CodeInvalidFormat, sentinel: ErrInvalidParamKey},
		{name: "non-ASCII digit", val: "id٣", code: validator.CodeInvalidFormat, sentinel: ErrInvalidParamKey},
	})
}

func TestValidateRequestID(t *testing.T) {
	t.Parallel()
	checkRule(t, ValidateRequestID, []ruleCase[string]{
		{name: "one character", val: "a"},
		{name: "uuid", val: "019a0000-0000-7000-8000-000000000001"},
		{name: "at max", val: strings.Repeat("a", 128)},
		{name: "over max", val: strings.Repeat("a", 129), code: validator.CodeInvalidFormat, sentinel: ErrInvalidRequestID},
		{name: "empty", val: "", code: validator.CodeInvalidFormat, sentinel: ErrInvalidRequestID},
		{name: "slash", val: "a/b", code: validator.CodeInvalidFormat, sentinel: ErrInvalidRequestID},
		{name: "space", val: "a b", code: validator.CodeInvalidFormat, sentinel: ErrInvalidRequestID},
	})
}
