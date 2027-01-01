//go:build unit

package httpkit

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/erresp"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
)

func TestBindQueryInt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		query        string
		defaultValue int
		want         int
		wantErr      error
		wantErrText  string
	}{
		{name: "missing", defaultValue: 20, want: 20},
		{name: "empty", query: "?size=", defaultValue: 20, want: 20},
		{name: "zero default", want: 0},
		{name: "negative default", defaultValue: -1, want: -1},
		{name: "explicit", query: "?size=5", defaultValue: 20, want: 5},
		{name: "zero", query: "?size=0", defaultValue: 20, want: 0},
		{name: "negative", query: "?size=-1", defaultValue: 20, want: -1},
		{name: "unrelated parameter", query: "?limit=5", defaultValue: 20, want: 20},
		{name: "letters", query: "?size=abc", wantErr: strconv.ErrSyntax},
		{name: "fraction", query: "?size=1.5", wantErr: strconv.ErrSyntax},
		{name: "leading zero", query: "?size=05", wantErrText: "not canonical:"},
		{name: "negative leading zero", query: "?size=-05", wantErrText: "not canonical:"},
		{name: "negative zero", query: "?size=-0", wantErrText: "not canonical:"},
		{name: "plus sign", query: "?size=%2B5", wantErrText: "not canonical:"},
		{name: "leading whitespace", query: "?size=%205", wantErr: strconv.ErrSyntax},
		{name: "trailing whitespace", query: "?size=5%20", wantErr: strconv.ErrSyntax},
		{name: "overflow", query: "?size=99999999999999999999999999999", wantErr: strconv.ErrRange},
		{name: "underflow", query: "?size=-99999999999999999999999999999", wantErr: strconv.ErrRange},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tt.query, nil)
			got, err := BindQueryInt(r, "size", tt.defaultValue)
			if tt.wantErr != nil || tt.wantErrText != "" {
				typed, ok := errors.AsType[*StatusError](err)
				if !ok || typed.Code != http.StatusBadRequest || typed.Response.Code != erresp.CodeValidation || typed.Err == nil {
					t.Fatalf("expected 400 validation_error, got %v", err)
				}
				fields := typed.Response.Errors
				if len(fields) != 1 || fields[0].Field != "size" || fields[0].Code != validator.CodeInvalidInteger {
					t.Fatalf("expected size/invalid_integer, got %+v", fields)
				}
			}
			if tt.wantErrText != "" {
				if !strings.Contains(errors.Unwrap(err).Error(), tt.wantErrText) {
					t.Fatalf("error: got %v, want %s", err, tt.wantErrText)
				}
			} else if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error: got %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("value: got %d, want %d", got, tt.want)
			}
		})
	}
}

// A missing or empty value is nil, which a given one never is, 0 included. What
// it takes for an integer is BindQueryInt's, which is built on it.
func TestBindQueryIntOptional(t *testing.T) {
	t.Parallel()

	zero, five := 0, 5
	for _, tt := range []struct {
		name, query string
		want        *int
	}{
		{"missing", "", nil},
		{"empty", "?size=", nil},
		{"unrelated parameter", "?limit=5", nil},
		{"zero", "?size=0", &zero},
		{"explicit", "?size=5", &five},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tt.query, nil)
			got, err := BindQueryIntOptional(r, "size")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("value: got %v, want %v", got, tt.want)
			}
		})
	}

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?size=abc", nil)
	if got, err := BindQueryIntOptional(r, "size"); got != nil || StatusCode(err) != http.StatusBadRequest {
		t.Errorf("letters: got %v, %v; want nil and a 400", got, err)
	}
}
