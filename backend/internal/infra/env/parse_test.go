//go:build unit

package env

import (
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/check"
)

// envTest is the variable the tests of one variable's reading set.
const envTest = "ENV_TEST"

// assertVarErrors fails the test unless errs holds one error for each of
// want, in order: a varError that names envTest, with that message.
func assertVarErrors(t *testing.T, errs []error, want ...string) {
	t.Helper()
	var got []string
	for _, err := range errs {
		ve, ok := errors.AsType[*varError](err)
		if !ok {
			t.Errorf("error %q is not a varError", err)
		} else if ve.name != envTest {
			t.Errorf("error %q: got variable %q, want %q", err, ve.name, envTest)
		}
		got = append(got, err.Error())
	}
	if !slices.Equal(got, want) {
		t.Errorf("errors: got %q, want %q", got, want)
	}
}

func TestOptional(t *testing.T) {
	for _, tt := range []struct {
		name string
		text string
		want int
		// wantErr is the one error reported, empty when there is none.
		wantErr string
	}{
		{name: "empty", text: "", want: 7},
		{name: "valid", text: "5", want: 5},
		{
			name: "doesn't parse", text: "five",
			wantErr: `parse env ENV_TEST: strconv.Atoi: parsing "five": invalid syntax`,
		},
		// Atoi returns the highest int with this error.
		{
			name: "parser returns a value with its error", text: "99999999999999999999",
			wantErr: `parse env ENV_TEST: strconv.Atoi: parsing "99999999999999999999": value out of range`,
		},
		{
			name: "fails the first check", text: "2",
			wantErr: "parse env ENV_TEST: must be at least 3, got 2",
		},
		{
			name: "fails the second check", text: "3",
			wantErr: "parse env ENV_TEST: must be 4 to 9, got 3",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(envTest, tt.text)

			var errs []error
			got := optional(&errs, envTest, 7, strconv.Atoi, check.AtLeast(3), check.Between(4, 9))
			if got != tt.want {
				t.Errorf("value: got %d, want %d", got, tt.want)
			}
			if tt.wantErr == "" {
				assertVarErrors(t, errs)
			} else {
				assertVarErrors(t, errs, tt.wantErr)
			}
		})
	}
}

func TestOptional_NoChecks(t *testing.T) {
	t.Setenv(envTest, "-5")

	var errs []error
	if got := optional(&errs, envTest, 7, strconv.Atoi); got != -5 {
		t.Errorf("value: got %d, want -5", got)
	}
	assertVarErrors(t, errs)
}

func TestOptional_ChecksDefault(t *testing.T) {
	t.Setenv(envTest, "")

	var errs []error
	if got := optional(&errs, envTest, 0, strconv.Atoi, check.AtLeast(1)); got != 0 {
		t.Errorf("value: got %d, want 0", got)
	}
	assertVarErrors(t, errs, "parse env ENV_TEST: must be at least 1, got 0")
}

// Each variable's error is added to those already collected.
func TestOptional_CollectsErrors(t *testing.T) {
	t.Setenv(envTest, "0")

	var errs []error
	optional(&errs, envTest, 7, strconv.Atoi, check.AtLeast(1))
	optional(&errs, envTest, 7, strconv.Atoi, check.AtLeast(2))
	assertVarErrors(t, errs,
		"parse env ENV_TEST: must be at least 1, got 0",
		"parse env ENV_TEST: must be at least 2, got 0")
}

func TestRequired(t *testing.T) {
	for _, tt := range []struct {
		name string
		text string
		want int
		// wantErr is the one error reported, empty when there is none.
		wantErr string
	}{
		{name: "empty", text: "", wantErr: "get env ENV_TEST: not set"},
		{name: "valid", text: "5", want: 5},
		{
			name: "doesn't parse", text: "five",
			wantErr: `parse env ENV_TEST: strconv.Atoi: parsing "five": invalid syntax`,
		},
		{
			name: "fails the first check", text: "2",
			wantErr: "parse env ENV_TEST: must be at least 3, got 2",
		},
		{
			name: "fails the second check", text: "3",
			wantErr: "parse env ENV_TEST: must be 4 to 9, got 3",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(envTest, tt.text)

			var errs []error
			got := required(&errs, envTest, strconv.Atoi, check.AtLeast(3), check.Between(4, 9))
			if got != tt.want {
				t.Errorf("value: got %d, want %d", got, tt.want)
			}
			if tt.wantErr == "" {
				assertVarErrors(t, errs)
			} else {
				assertVarErrors(t, errs, tt.wantErr)
			}
		})
	}
}
