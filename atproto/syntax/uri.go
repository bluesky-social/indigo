package syntax

import (
	"errors"
	"regexp"
	"strings"
)

var uriSchemeChars = newCharset(asciiLower, ".-")
var uriChars = newCharset(asciiLower, asciiUpper, asciiDigit, "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~")
var uriRegex = regexp.MustCompile(`^[a-z][a-z.-]{0,80}:[[:graph:]]+$`)

// Represents an arbitrary URI in string format, as would pass Lexicon syntax validation.
//
// The syntax is minimal and permissive, designed for fast verification and exact-string passthrough, not schema-specific parsing or validation. For example, will not validate AT-URI or DID strings.
//
// Always use [ParseURI] instead of wrapping strings directly, especially when working with network input.
type URI string

func ParseURI(raw string) (URI, error) {
	if raw == "" {
		return "", errors.New("expected URI, got empty string")
	}
	if len(raw) > 8192 {
		return "", errors.New("URI is too long (8192 chars max)")
	}

	scheme, rest, ok := strings.Cut(raw, ":")
	if scheme == "" {
		return "", errors.New("URI scheme is empty")
	}
	if len(scheme) > 80 {
		return "", errors.New("URI scheme is too long")
	}
	if !uriSchemeChars.matches(scheme) {
		return "", errors.New("URI scheme does not match allowed characters")
	}
	if scheme[0:1] == "." || scheme[0:1] == "-" {
		return "", errors.New("URI scheme does not match allowed characters")
	}
	if !ok || rest == "" {
		return "", errors.New("URI is empty after scheme")
	}

	if !uriChars.matches(rest) {
		return "", errors.New("URI does not match allowed characters")
	}

	return URI(raw), nil
}

func (u URI) String() string {
	return string(u)
}

func (u URI) MarshalText() ([]byte, error) {
	return []byte(u.String()), nil
}

func (u *URI) UnmarshalText(text []byte) error {
	uri, err := ParseURI(string(text))
	if err != nil {
		return err
	}
	*u = uri
	return nil
}
