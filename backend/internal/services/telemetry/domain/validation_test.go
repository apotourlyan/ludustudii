//go:build unit

package domain

import (
	"errors"
	"strings"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/validator"
)

// assertCheck fails the test unless err is nil when valid, or a
// *validator.FieldError for field with code invalid_format wrapping sentinel.
func assertCheck(t *testing.T, err error, valid bool, field string, sentinel error) {
	t.Helper()
	if valid {
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		return
	}
	fe, ok := errors.AsType[*validator.FieldError](err)
	if !ok || fe.Field != field || fe.Code != validator.CodeInvalidFormat || !errors.Is(err, sentinel) {
		t.Errorf("error: got %v, want %s invalid_format wrapping %v", err, field, sentinel)
	}
}

func TestValidateOneOf(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		val   string
		valid bool
	}{
		{"ended", true},
		{"changed", true},
		{"", false},
		{"Ended", false},
		{"ended ", false},
	} {
		assertCheck(t, ValidateOneOf("change", tc.val, SessionChanges), tc.valid, "change", ErrNotAllowed)
	}
}

func TestValidateUUID(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		val   string
		valid bool
	}{
		{"3f2c8a4e-1b7d-4c2e-9a6f-0d5e7b8c9a1f", true}, // version 4
		{"019a0000-0000-7000-8000-000000000001", true}, // version 7
		{"", false},
		{"3F2C8A4E-1B7D-4C2E-9A6F-0D5E7B8C9A1F", false},
		{"3f2c8a4e1b7d4c2e9a6f0d5e7b8c9a1f", false},
		{"{3f2c8a4e-1b7d-4c2e-9a6f-0d5e7b8c9a1f}", false},
		{"urn:uuid:3f2c8a4e-1b7d-4c2e-9a6f-0d5e7b8c9a1f", false},
		{"3f2c8a4e-1b7d-4c2e-9a6f-0d5e7b8c9a1", false},
	} {
		assertCheck(t, ValidateUUID("app_load_id", tc.val), tc.valid, "app_load_id", ErrInvalidUUID)
	}
}

// A request ID is optional, and when present follows the X-Request-Id
// header's rules.
func TestValidateRequestID(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		val   string
		valid bool
	}{
		{"", true},
		{"a", true},
		{"Client-1.2_x", true},
		{strings.Repeat("a", 128), true},
		{strings.Repeat("a", 129), false},
		{"client/id", false},
		{"client id", false},
		{"clïent", false},
	} {
		assertCheck(t, ValidateRequestID("request_id", tc.val), tc.valid, "request_id", ErrInvalidRequestID)
	}
}
