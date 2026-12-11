//go:build unit

package domain

import (
	"errors"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/validator"
)

func TestValidParamKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		key  string
		want bool
	}{
		{name: "lowercase", key: "id", want: true},
		{name: "camel case", key: "cardId", want: true},
		{name: "splat", key: "_splat", want: true},
		{name: "underscore alone", key: "_", want: true},
		{name: "one letter", key: "a", want: true},
		{name: "digits after the first", key: "id2", want: true},
		{name: "empty", key: ""},
		{name: "leading digit", key: "1id"},
		{name: "hyphen", key: "card-id"},
		{name: "dollar", key: "$id"},
		{name: "space", key: "card id"},
		{name: "non-ASCII letter", key: "clé"},
		{name: "non-ASCII digit", key: "id٣"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := ValidParamKey(tt.key); got != tt.want {
				t.Errorf("ValidParamKey(%q): got %v, want %v", tt.key, got, tt.want)
			}
		})
	}
}

func TestValidateParamKey(t *testing.T) {
	t.Parallel()

	if err := ValidateParamKey("params", "id"); err != nil {
		t.Errorf("valid key: unexpected error: %v", err)
	}
	err := ValidateParamKey("params", "card-id")
	fe, ok := errors.AsType[*validator.FieldError](err)
	if !ok || fe.Field != "params" || fe.Code != validator.CodeInvalidFormat {
		t.Fatalf("invalid key: got %v, want a params invalid_format field error", err)
	}
	if !errors.Is(err, ErrInvalidParamKey) {
		t.Errorf("invalid key: got %v, want %v", err, ErrInvalidParamKey)
	}
}
