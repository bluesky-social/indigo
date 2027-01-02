package syntax

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var aturiRegex = regexp.MustCompile(`^at:\/\/(?P<authority>[a-zA-Z0-9._:%-]+)(\/(?P<collection>[a-zA-Z0-9-.]+)(\/(?P<rkey>[a-zA-Z0-9_~.:-]{1,512}))?)?$`)

// String type which represents a syntaxtually valid AT URI, as would pass Lexicon syntax validation for the 'at-uri' field (no query or fragment parts)
//
// Always use [ParseATURI] instead of wrapping strings directly, especially when working with input.
//
// Syntax specification: https://atproto.com/specs/at-uri-scheme
type ATURI string

func ParseATURI(raw string) (ATURI, error) {
	if len(raw) > 8192 {
		return "", errors.New("ATURI is too long (8192 chars max)")
	}

	rest, ok := strings.CutPrefix(raw, "at://")
	if !ok {
		return "", errors.New("AT-URI prefix did not match 'at://'")
	}

	authority, rest, ok := strings.Cut(rest, "/")
	_, err := ParseAtIdentifier(authority)
	if err != nil {
		return "", fmt.Errorf("AT-URI authority section neither a DID nor Handle: %s", authority)
	}
	if !ok {
		return ATURI(raw), nil
	}

	collection, rest, ok := strings.Cut(rest, "/")
	_, err = ParseNSID(collection)
	if err != nil {
		return "", fmt.Errorf("AT-URI collection not a valid NSID: %s", collection)
	}
	if !ok {
		return ATURI(raw), nil
	}

	rkey, rest, ok := strings.Cut(rest, "/")
	_, err = ParseRecordKey(rkey)
	if err != nil {
		return "", fmt.Errorf("AT-URI record key not valid: %s", rkey)
	}
	if !ok {
		return ATURI(raw), nil
	}

	return "", fmt.Errorf("AT-URI has too many path segments")
}

// Every valid ATURI has a valid AtIdentifier in the authority position.
//
// If this ATURI is malformed, returns empty
func (n ATURI) Authority() AtIdentifier {
	rest, ok := strings.CutPrefix(string(n), "at://")
	if !ok {
		return ""
	}
	raw, _, _ := strings.Cut(rest, "/")
	atid, err := ParseAtIdentifier(raw)
	if err != nil {
		return ""
	}
	return atid
}

// Returns path segment, without leading slash, as would be used in an atproto repository key. Or empty string if there is no path.
func (n ATURI) Path() string {
	col := n.Collection()
	if col == "" {
		return ""
	}
	rkey := n.RecordKey()
	if string(rkey) == "" {
		// TODO: this should probably return empty string, not collection
		return string(col)
	}
	return string(col) + "/" + string(rkey)
}

// Returns a valid NSID if there is one in the appropriate part of the path, otherwise empty.
func (n ATURI) Collection() NSID {
	rest, ok := strings.CutPrefix(string(n), "at://")
	if !ok {
		return NSID("")
	}
	// authority
	_, rest, ok = strings.Cut(rest, "/")
	if !ok {
		return NSID("")
	}

	raw, _, _ := strings.Cut(rest, "/")
	nsid, err := ParseNSID(raw)
	if err != nil {
		return NSID("")
	}
	return nsid
}

func (n ATURI) RecordKey() RecordKey {
	rest, ok := strings.CutPrefix(string(n), "at://")
	if !ok {
		return RecordKey("")
	}
	// authority
	_, rest, ok = strings.Cut(rest, "/")
	if !ok {
		return RecordKey("")
	}
	// collection
	_, rest, ok = strings.Cut(rest, "/")
	if !ok {
		return RecordKey("")
	}

	raw, _, _ := strings.Cut(rest, "/")
	rkey, err := ParseRecordKey(raw)
	if err != nil {
		return RecordKey("")
	}
	return rkey
}

func (n ATURI) Normalize() ATURI {
	auth := n.Authority()
	if auth == "" {
		// invalid AT-URI; return the current value (!)
		return n
	}
	coll := n.Collection()
	if coll == NSID("") {
		return ATURI("at://" + auth.Normalize().String())
	}
	rkey := n.RecordKey()
	if rkey == RecordKey("") {
		return ATURI("at://" + auth.Normalize().String() + "/" + coll.Normalize().String())
	}
	return ATURI("at://" + auth.Normalize().String() + "/" + coll.Normalize().String() + "/" + rkey.String())
}

func (n ATURI) String() string {
	return string(n)
}

func (a ATURI) MarshalText() ([]byte, error) {
	return []byte(a.String()), nil
}

func (a *ATURI) UnmarshalText(text []byte) error {
	aturi, err := ParseATURI(string(text))
	if err != nil {
		return err
	}
	*a = aturi
	return nil
}
