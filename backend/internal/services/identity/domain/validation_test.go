//go:build unit

package domain

import (
	"errors"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/validator"
)

type validation struct {
	name     string
	val      string
	wantCode string
	wantErr  error
}

func checkValidation(t *testing.T, field string, validate func(string) error, tests []validation) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := validate(tt.val)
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

	checkValidation(t, "email", ValidateEmail, []validation{
		{name: "simple", val: "armen@example.com"},
		{name: "untrimmed", val: " a@b", wantCode: validator.CodeUntrimmed},
		{name: "not NFC", val: "rené@b", wantCode: validator.CodeNormalized},
		{name: "empty", val: "", wantCode: validator.CodeRequired},
	})
}

func TestValidatePassword(t *testing.T) {
	t.Parallel()

	checkValidation(t, "password", ValidatePassword, []validation{
		{name: "spaces at the ends", val: "  correct horse battery  "},
		{name: "empty", val: "", wantCode: validator.CodeRequired},
	})
}
