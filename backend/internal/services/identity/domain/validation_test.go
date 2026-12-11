//go:build unit

package domain

import (
	"errors"
	"strings"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/validator"
)

type validation struct {
	name     string
	val      string
	wantCode string
	wantErr  error
}

func checkValidation(t *testing.T, field string, validate func(field, val string) error, tests []validation) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := validate(field, tt.val)
			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			fe, ok := errors.AsType[*validator.FieldError](err)
			if !ok {
				t.Fatalf("error: got %v, want *validator.FieldError", err)
			}
			if fe.Field != field || fe.Code != tt.wantCode {
				t.Errorf("field error: got %s/%s, want %s/%s", fe.Field, fe.Code, field, tt.wantCode)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("err: got %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateEmail(t *testing.T) {
	t.Parallel()

	local := strings.Repeat("a", EmailMaxLength-len("@b"))
	checkValidation(t, "email", ValidateEmail, []validation{
		{name: "valid", val: "user@example.com"},
		{name: "at max length", val: local + "@b"},
		{name: "at max length in runes", val: strings.Repeat("é", EmailMaxLength-2) + "@b"},
		{name: "untrimmed", val: " a@b", wantCode: validator.CodeUntrimmed, wantErr: validator.ErrUntrimmed},
		{name: "not NFC", val: "rene\u0301@b", wantCode: validator.CodeNormalized, wantErr: validator.ErrNormalized},
		{name: "uppercase", val: "User@example.com", wantCode: validator.CodeNormalized, wantErr: validator.ErrNotLowercase},
		{name: "empty", val: "", wantCode: validator.CodeRequired, wantErr: validator.ErrRequired},
		{name: "over max length", val: "a" + local + "@b", wantCode: validator.CodeMaxLength, wantErr: validator.ErrMaxLength},
		{name: "not an email", val: "user.example.com", wantCode: validator.CodeInvalidFormat, wantErr: validator.ErrInvalidEmail},

		// The first failed check is reported.
		{name: "trim checked before NFC", val: " rene\u0301@b", wantCode: validator.CodeUntrimmed},
		{name: "NFC checked before case", val: "RENE\u0301@b", wantCode: validator.CodeNormalized, wantErr: validator.ErrNormalized},
		{name: "length checked before format", val: strings.Repeat("a", EmailMaxLength+1), wantCode: validator.CodeMaxLength},
	})
}

func TestValidatePassword(t *testing.T) {
	t.Parallel()

	checkValidation(t, "password", ValidatePassword, []validation{
		{name: "at min length", val: strings.Repeat("a", PasswordMinLength)},
		{name: "at max length", val: strings.Repeat("a", PasswordMaxLength)},
		{name: "at max length in runes", val: strings.Repeat("\U0001F600", PasswordMaxLength)},
		{name: "spaces at the ends", val: "  correct horse battery  "},
		{name: "only spaces", val: strings.Repeat(" ", PasswordMinLength)},
		{name: "not NFC", val: "Cafe\u0301 is a long password", wantCode: validator.CodeNormalized, wantErr: validator.ErrNormalized},
		{name: "empty", val: "", wantCode: validator.CodeRequired, wantErr: validator.ErrRequired},
		{name: "control character", val: "correct\thorse battery", wantCode: validator.CodeInvalidCharacters, wantErr: validator.ErrInvalidCharacters},
		{name: "under min length", val: strings.Repeat("a", PasswordMinLength-1), wantCode: validator.CodeMinLength, wantErr: validator.ErrMinLength},
		{name: "under min length in runes", val: strings.Repeat("é", PasswordMinLength-1), wantCode: validator.CodeMinLength},
		{name: "over max length", val: strings.Repeat("a", PasswordMaxLength+1), wantCode: validator.CodeMaxLength, wantErr: validator.ErrMaxLength},

		// The first failed check is reported.
		{name: "characters checked before length", val: "\x00", wantCode: validator.CodeInvalidCharacters},
		{name: "NFC checked before characters", val: "e\u0301\x00", wantCode: validator.CodeNormalized},
	})
}

func TestValidateLoginEmail(t *testing.T) {
	t.Parallel()

	checkValidation(t, "email", ValidateLoginEmail, []validation{
		{name: "valid", val: "user@example.com"},
		{name: "not an email is left to the lookup", val: "user"},
		{name: "at max length in runes", val: strings.Repeat("é", EmailMaxLength)},
		{name: "empty", val: "", wantCode: validator.CodeRequired, wantErr: validator.ErrRequired},
		{name: "over max length", val: strings.Repeat("a", EmailMaxLength+1), wantCode: validator.CodeMaxLength, wantErr: validator.ErrMaxLength},
	})
}

func TestValidateLoginPassword(t *testing.T) {
	t.Parallel()

	checkValidation(t, "password", ValidateLoginPassword, []validation{
		{name: "under the min length for new passwords", val: "short"},
		{name: "control character", val: "correct\thorse"},
		{name: "at max length in runes", val: strings.Repeat("\U0001F600", PasswordMaxLength)},
		{name: "empty", val: "", wantCode: validator.CodeRequired, wantErr: validator.ErrRequired},
		{name: "over max length", val: strings.Repeat("a", PasswordMaxLength+1), wantCode: validator.CodeMaxLength, wantErr: validator.ErrMaxLength},
	})
}
