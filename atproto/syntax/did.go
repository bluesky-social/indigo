package syntax

import (
	"errors"
	"regexp"
	"strings"
)

// Represents a syntaxtually valid DID identifier, as would pass Lexicon syntax validation.
//
// Always use [ParseDID] instead of wrapping strings directly, especially when working with input.
//
// Syntax specification: https://atproto.com/specs/did
type DID string

var didMethodChars = newCharset(asciiLower)
var didIdentChars = newCharset(asciiLower, asciiUpper, asciiDigit, "._:%-")
var didRegex = regexp.MustCompile(`^did:[a-z]+:[a-zA-Z0-9._:%-]*[a-zA-Z0-9._-]$`)

func isASCIIAlphaNum(c rune) bool {
	if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
		return true
	}
	return false
}

func ParseDID(raw string) (DID, error) {

	if raw == "" {
		return "", errors.New("expected DID, got empty string")
	}
	if len(raw) > 2*1024 {
		return "", errors.New("DID is too long (2048 chars max)")
	}

	rest, ok := strings.CutPrefix(raw, "did:")
	if !ok {
		return "", errors.New("DID prefix did not match 'did:'")
	}

	method, ident, ok := strings.Cut(rest, ":")
	if len(method) == 0 {
		return "", errors.New("DID method empty")
	}
	if !didMethodChars.matches(method) {
		return "", errors.New("DID method did not match allowed characters")
	}
	if !ok {
		return "", errors.New("DID missing identifier part")
	}

	if len(ident) == 0 {
		return "", errors.New("DID identifier empty")
	}
	if !didIdentChars.matches(ident) {
		return "", errors.New("DID identifier did not match allowed characters")
	}
	if ident[len(ident)-1] == ':' || ident[len(ident)-1] == '%' {
		return "", errors.New("DID identifier ended with forbidden character")
	}

	return DID(raw), nil
}

// The "method" part of the DID, between the 'did:' prefix and the final identifier segment, normalized to lower-case.
func (d DID) Method() string {
	// syntax guarantees that there are at least 3 parts of split
	parts := strings.SplitN(string(d), ":", 3)
	if len(parts) < 2 {
		// this should be impossible; return empty to avoid out-of-bounds
		return ""
	}
	return strings.ToLower(parts[1])
}

// The final "identifier" segment of the DID
func (d DID) Identifier() string {
	// syntax guarantees that there are at least 3 parts of split
	parts := strings.SplitN(string(d), ":", 3)
	if len(parts) < 3 {
		// this should be impossible; return empty to avoid out-of-bounds
		return ""
	}
	return parts[2]
}

func (d DID) AtIdentifier() AtIdentifier {
	return AtIdentifier(d)
}

func (d DID) String() string {
	return string(d)
}

func (d DID) MarshalText() ([]byte, error) {
	return []byte(d.String()), nil
}

func (d *DID) UnmarshalText(text []byte) error {
	did, err := ParseDID(string(text))
	if err != nil {
		return err
	}
	*d = did
	return nil
}
