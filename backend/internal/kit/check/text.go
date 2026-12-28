package check

import (
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
)

// Trimmed checks that val has no leading or trailing white space.
func Trimmed(val string) error {
	if val != strings.TrimSpace(val) {
		return ErrUntrimmed
	}
	return nil
}

// Normalized checks that val is in Unicode NFC.
func Normalized(val string) error {
	if val != norm.NFC.String(val) {
		return ErrNormalized
	}
	return nil
}

// Lowercase checks that val has no uppercase letters, as strings.ToLower
// leaves it.
func Lowercase(val string) error {
	if val != strings.ToLower(val) {
		return ErrNotLowercase
	}
	return nil
}

// Matches returns a check that pattern matches a text, or a part of it when
// the pattern isn't anchored with ^ and $. Its error gives the pattern.
func Matches(pattern *regexp.Regexp) func(string) error {
	return func(val string) error {
		if !pattern.MatchString(val) {
			return fmt.Errorf("%w %s", ErrNoMatch, pattern)
		}
		return nil
	}
}

// UUID checks that val is a UUID of any version in canonical form:
// lowercase and hyphenated, without braces or a urn:uuid: prefix.
func UUID(val string) error {
	if _, ok := canonicalUUID(val); !ok {
		return ErrInvalidUUID
	}
	return nil
}

// UUID7 checks that val is a UUID version 7 (RFC 9562 variant) in canonical
// form, as UUID checks it.
func UUID7(val string) error {
	id, ok := canonicalUUID(val)
	if !ok || id.Version() != 7 || id.Variant() != uuid.RFC4122 {
		return ErrInvalidUUID7
	}
	return nil
}

// canonicalUUID parses val and reports whether it is a UUID in canonical
// form, which is how the parsed UUID prints.
func canonicalUUID(val string) (uuid.UUID, bool) {
	id, err := uuid.Parse(val)
	return id, err == nil && id.String() == val
}

// Email checks that val is an email address in the syntax of RFC 5322, as
// net/mail parses it, and nothing else: a display name, angle brackets, a
// comment or quotes that the parser drops make it invalid. It checks syntax
// only, not that the domain is a host name or receives mail.
func Email(val string) error {
	addr, err := mail.ParseAddress(val)
	if err != nil || addr.Address != val {
		return ErrInvalidEmail
	}
	return nil
}

// NoControlCharacters checks that val has no control characters (Unicode
// category Cc) and no U+FFFD, which stands in for invalid UTF-8.
func NoControlCharacters(val string) error {
	if strings.ContainsFunc(val, isControlOrReplacement) {
		return ErrInvalidCharacters
	}
	return nil
}

func isControlOrReplacement(r rune) bool {
	return unicode.Is(unicode.Cc, r) || r == unicode.ReplacementChar
}
