package syntax

import (
	"fmt"
	"strings"
)

// String type which represents any syntaxtually valid 'at:' URI: either global (at://) or space (at:space/). This is the syntax used for Lexicon string format 'at-uri'.
//
// Syntax specification: https://atproto.com/specs/at-uri-scheme
type AnyATURI string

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

func (n AnyATURI) IsSpaceURI() bool {
	return strings.HasPrefix(string(n), "at:space/")
}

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
