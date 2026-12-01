//go:build unit

package sanitizer

import "testing"

func TestString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		val  string
		want string
	}{
		{name: "empty", val: "", want: ""},
		{name: "clean", val: "Value", want: "Value"},
		{name: "leading and trailing spaces", val: "  Value  ", want: "Value"},
		{name: "tabs and newlines", val: "\t\nValue\n\t", want: "Value"},
		{name: "unicode whitespace", val: "\u00A0Value\u2003", want: "Value"},
		{name: "whitespace only", val: " \t\r\n ", want: ""},
		{name: "inner whitespace kept", val: " A  \n Value ", want: "A  \n Value"},
		{name: "precomposed kept", val: "Caf\u00E9", want: "Caf\u00E9"},
		{name: "decomposed composed", val: "Cafe\u0301", want: "Caf\u00E9"},
		{name: "decomposed and untrimmed", val: " Cafe\u0301 ", want: "Caf\u00E9"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := String(tt.val)
			if got != tt.want {
				t.Fatalf("string: got %q, want %q", got, tt.want)
			}
			if again := String(got); again != got {
				t.Errorf("not idempotent: got %q, want %q", again, got)
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		val  string
		want string
	}{
		{name: "white space kept", val: " \t pass word \n", want: " \t pass word \n"},
		{name: "decomposed composed, white space kept", val: " Cafe\u0301 ", want: " Caf\u00E9 "},
		{name: "case kept", val: "MixedCase", want: "MixedCase"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := Normalize(tt.val); got != tt.want {
				t.Errorf("Normalize(%q): got %q, want %q", tt.val, got, tt.want)
			}
		})
	}
}

func TestEmail(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		val  string
		want string
	}{
		{name: "empty", val: "", want: ""},
		{name: "clean", val: "user@example.com", want: "user@example.com"},
		{name: "untrimmed and mixed case", val: "  User@Example.COM \n", want: "user@example.com"},
		{name: "unicode whitespace", val: "\u00A0x@y\u2003", want: "x@y"},
		{name: "precomposed uppercase", val: "Ren\u00C9@example.com", want: "ren\u00E9@example.com"},
		{name: "decomposed composed", val: "Rene\u0301@example.com", want: "ren\u00E9@example.com"},
		{name: "decomposed uppercase lowercased then composed", val: "RENE\u0301@EXAMPLE.COM", want: "ren\u00E9@example.com"},
		// No precomposed capital J with caron exists, but a small one does.
		{name: "lowercased then composed again", val: "J\u030C@example.com", want: "\u01F0@example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := Email(tt.val)
			if got != tt.want {
				t.Fatalf("email: got %q, want %q", got, tt.want)
			}
			if again := Email(got); again != got {
				t.Errorf("not idempotent: got %q, want %q", again, got)
			}
		})
	}
}
