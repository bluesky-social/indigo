package syntax

import (
	"errors"
	"regexp"
	"strings"
)

var nsidRegex = regexp.MustCompile(`^[a-zA-Z]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)+(\.[a-zA-Z]([a-zA-Z0-9]{0,62})?)$`)

// String type which represents a syntaxtually valid Namespace Identifier (NSID), as would pass Lexicon syntax validation.
//
// Always use [ParseNSID] instead of wrapping strings directly, especially when working with input.
//
// Syntax specification: https://atproto.com/specs/nsid
type NSID string

func ParseNSID(raw string) (NSID, error) {
	if raw == "" {
		return "", errors.New("expected NSID, got empty string")
	}
	if len(raw) > 317 {
		return "", errors.New("NSID is too long (317 chars max)")
	}

	tld, rest, ok := strings.Cut(raw, ".")
	if !isValidDomainPart(tld) {
		return "", errors.New("NSID domain syntax not valid")
	}
	if digitChars.matches(tld[0:1]) {
		return "", errors.New("NSID domain syntax not valid")
	}
	if !ok {
		return "", errors.New("NSID has too few segments")
	}
	part, rest, ok := strings.Cut(rest, ".")
	if !isValidDomainPart(part) {
		return "", errors.New("NSID domain syntax not valid")
	}
	if !ok {
		return "", errors.New("NSID has too few segments")
	}

	for {
		part, rest, ok = strings.Cut(rest, ".")
		if ok {
			if !isValidDomainPart(part) {
				return "", errors.New("NSID domain syntax not valid")
			}
		} else {
			if !isValidNSIDName(part) {
				return "", errors.New("NSID name syntax not valid")
			}
			break
		}
	}
	return NSID(raw), nil
}

var digitChars = newCharset(asciiDigit)
var dnsPartChars = newCharset(asciiLower, asciiUpper, asciiDigit, "-")
var nsidNameChars = newCharset(asciiLower, asciiUpper, asciiDigit)

func isValidDomainPart(raw string) bool {
	if raw == "" || len(raw) > 63 {
		return false
	}
	if raw[0] == '-' || raw[len(raw)-1] == '-' {
		return false
	}
	if !dnsPartChars.matches(raw) {
		return false
	}
	return true
}

func isValidNSIDName(raw string) bool {
	if raw == "" || len(raw) > 63 {
		return false
	}
	if digitChars.matches(raw[0:1]) {
		return false
	}
	if !nsidNameChars.matches(raw) {
		return false
	}
	return true
}

// Authority domain name, in regular DNS order, not reversed order, normalized to lower-case.
func (n NSID) Authority() string {
	parts := strings.Split(string(n), ".")
	if len(parts) < 2 {
		// something has gone wrong (would not validate); return empty string instead
		return ""
	}
	// NSID must have at least two parts, verified by ParseNSID
	parts = parts[:len(parts)-1]
	// reverse
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	return strings.ToLower(strings.Join(parts, "."))
}

func (n NSID) Name() string {
	parts := strings.Split(string(n), ".")
	return parts[len(parts)-1]
}

func (n NSID) String() string {
	return string(n)
}

func (n NSID) Normalize() NSID {
	parts := strings.Split(string(n), ".")
	if len(parts) < 2 {
		// something has gone wrong (would not validate); just return the whole identifier
		return n
	}
	name := parts[len(parts)-1]
	prefix := strings.ToLower(strings.Join(parts[:len(parts)-1], "."))
	return NSID(prefix + "." + name)
}

func (n NSID) MarshalText() ([]byte, error) {
	return []byte(n.String()), nil
}

func (n *NSID) UnmarshalText(text []byte) error {
	nsid, err := ParseNSID(string(text))
	if err != nil {
		return err
	}
	*n = nsid
	return nil
}
