package syntax

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var spacerefRegex = regexp.MustCompile(`^at:space\/(?P<authority>[a-zA-Z0-9._:%-]+)\/(?P<stype>[a-zA-Z0-9.-]+)\/(?P<skey>[a-zA-Z0-9_~.:-]{1,512})$`)

// String type which represents a syntaxtually valid AT space URI referencing a space, with space authority, space type, and space key.
//
// Use [ParseSpaceRef] instead of wrapping strings directly when working with external input.
//
// Syntax specification: https://github.com/bluesky-social/proposals/tree/main/0016-permissioned-data#addressing
type SpaceRef string

func NewSpaceRef(authority DID, stype NSID, skey RecordKey) SpaceRef {
	return SpaceRef("at:space/" + authority.String() + "/" + stype.String() + "/" + skey.String())
}

func ParseSpaceRef(raw string) (SpaceRef, error) {
	if len(raw) > 8192 {
		return "", errors.New("Space ref is too long (8192 chars max)")
	}

	rest, ok := strings.CutPrefix(raw, "at:space/")
	if !ok {
		return "", errors.New("Space Ref prefix did not match 'at:space/'")
	}
	authority, rest, ok := strings.Cut(rest, "/")
	_, err := ParseDID(authority)
	if err != nil {
		return "", fmt.Errorf("Space Ref authority section not a DID: %s", authority)
	}
	if !ok {
		return "", errors.New("Space Ref missing parts")
	}

	stype, rest, ok := strings.Cut(rest, "/")
	_, err = ParseNSID(stype)
	if err != nil {
		return "", fmt.Errorf("Space Ref space-type not a valid NSID: %s", stype)
	}
	if !ok {
		return "", errors.New("Space Ref missing parts")
	}

	skey, rest, ok := strings.Cut(rest, "/")
	_, err = ParseRecordKey(skey)
	if err != nil {
		return "", fmt.Errorf("Space Ref space-key not valid: %s", skey)
	}
	if !ok {
		// space-ref size
		return SpaceRef(raw), nil
	}

	return "", fmt.Errorf("Space Ref has too many path segments")
}

// Every valid SpaceRef has a valid DID in the authority position.
//
// If this SpaceRef is malformed, returns empty
func (n SpaceRef) SpaceAuthority() DID {
	rest, ok := strings.CutPrefix(string(n), "at:space/")
	if !ok {
		return ""
	}
	raw, _, _ := strings.Cut(rest, "/")
	did, err := ParseDID(raw)
	if err != nil {
		return ""
	}
	return did
}

func (n SpaceRef) SpaceType() NSID {
	rest, ok := strings.CutPrefix(string(n), "at:space/")
	if !ok {
		return ""
	}
	// space authority
	_, rest, ok = strings.Cut(rest, "/")
	if !ok {
		return ""
	}

	raw, _, _ := strings.Cut(rest, "/")
	nsid, err := ParseNSID(raw)
	if err != nil {
		return ""
	}
	return nsid
}

func (n SpaceRef) SpaceKey() RecordKey {
	rest, ok := strings.CutPrefix(string(n), "at:space/")
	if !ok {
		return ""
	}
	// space authority
	_, rest, ok = strings.Cut(rest, "/")
	if !ok {
		return ""
	}
	// space type
	_, rest, ok = strings.Cut(rest, "/")
	if !ok {
		return ""
	}

	raw, _, _ := strings.Cut(rest, "/")
	rkey, err := ParseRecordKey(raw)
	if err != nil {
		return ""
	}
	return rkey
}

func (n SpaceRef) String() string {
	return string(n)
}

func (a SpaceRef) MarshalText() ([]byte, error) {
	return []byte(a.String()), nil
}

func (a *SpaceRef) UnmarshalText(text []byte) error {
	spaceref, err := ParseSpaceRef(string(text))
	if err != nil {
		return err
	}
	*a = spaceref
	return nil
}
