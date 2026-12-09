package syntax

import (
	"fmt"
	"strings"
)

// String type which represents any syntaxtually valid 'at:' URI: either global (at://) or space (at:space/). This is the syntax used for Lexicon string format 'at-uri'.
//
// Syntax specification: https://atproto.com/specs/at-uri-scheme
type AnyATURI string

// ParseAnyATURI verifies the syntax of a raw string as being [AnyATURI].
//
// On success it casts the input string to the [AnyATURI] type without any modification. On failure it returns an empty string.
func ParseAnyATURI(raw string) (AnyATURI, error) {
	if strings.HasPrefix(raw, "at://") {
		if _, err := ParseATURI(raw); err != nil {
			return "", err
		}
		return AnyATURI(raw), nil
	}
	if strings.HasPrefix(raw, "at:space/") {
		if _, err := ParseSpaceURI(raw); err != nil {
			return "", err
		}
		return AnyATURI(raw), nil
	}
	return "", fmt.Errorf("AT-URI is neither global nor space URI")
}

// IsSpaceURI returns true if the URI is under the 'at:space' hierarchy.
//
// This method does not re-verify the overall URI syntax (aka, does not call[ParseSpaceURI].
func (n AnyATURI) IsSpaceURI() bool {
	return strings.HasPrefix(string(n), "at:space/")
}

// Casts the URI back to simple 'string'.
func (n AnyATURI) String() string {
	return string(n)
}

func (a AnyATURI) MarshalText() ([]byte, error) {
	return []byte(a.String()), nil
}

func (a *AnyATURI) UnmarshalText(text []byte) error {
	aturi, err := ParseAnyATURI(string(text))
	if err != nil {
		return err
	}
	*a = aturi
	return nil
}
