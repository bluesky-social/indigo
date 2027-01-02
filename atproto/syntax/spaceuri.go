package syntax

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var spaceuriRegex = regexp.MustCompile(`^at:space\/(?P<authority>[a-zA-Z0-9._:%-]+)\/(?P<stype>[a-zA-Z0-9.-]+)\/(?P<skey>[a-zA-Z0-9_~.:-]{1,512})(\/(?P<repo>[a-zA-Z0-9._:%-]+)(\/(?P<collection>[a-zA-Z0-9-.]+)(\/(?P<rkey>[a-zA-Z0-9_~.:-]{1,512}))?)?)?$`)

// String type which represents a syntaxtually valid AT space URI referencing at least a space ("space ref"), and possibly an author repository, collection, and record.
//
// Use [ParseSpaceURI] instead of wrapping strings directly when working with external input.
//
// Syntax specification: https://github.com/bluesky-social/proposals/tree/main/0016-permissioned-data#addressing
type SpaceURI string

func ParseSpaceURI(raw string) (SpaceURI, error) {
	if len(raw) > 8192 {
		return "", errors.New("Space URI is too long (8192 chars max)")
	}

	rest, ok := strings.CutPrefix(raw, "at:space/")
	if !ok {
		return "", errors.New("Space URI prefix did not match 'at:space/'")
	}
	authority, rest, ok := strings.Cut(rest, "/")
	_, err := ParseDID(authority)
	if err != nil {
		return "", fmt.Errorf("Space URI authority section not a DID: %s", authority)
	}
	if !ok {
		return "", errors.New("Space URI missing parts")
	}

	stype, rest, ok := strings.Cut(rest, "/")
	_, err = ParseNSID(stype)
	if err != nil {
		return "", fmt.Errorf("Space URI space-type not a valid NSID: %s", stype)
	}
	if !ok {
		return "", errors.New("Space URI missing parts")
	}

	skey, rest, ok := strings.Cut(rest, "/")
	_, err = ParseRecordKey(skey)
	if err != nil {
		return "", fmt.Errorf("Space URI space-key not valid: %s", skey)
	}
	if !ok {
		// space-ref size
		return SpaceURI(raw), nil
	}

	repo, rest, ok := strings.Cut(rest, "/")
	_, err = ParseDID(repo)
	if err != nil {
		return "", fmt.Errorf("Space URI repo account not a valid DID: %s", repo)
	}
	if !ok {
		return "", errors.New("Space URI missing parts")
	}

	collection, rest, ok := strings.Cut(rest, "/")
	_, err = ParseNSID(collection)
	if err != nil {
		return "", fmt.Errorf("Space URI collection not a valid NSID: %s", collection)
	}
	if !ok {
		return "", errors.New("Space URI missing parts")
	}

	rkey, rest, ok := strings.Cut(rest, "/")
	_, err = ParseRecordKey(rkey)
	if err != nil {
		return "", fmt.Errorf("Space URI record-key not valid: %s", rkey)
	}
	if !ok {
		// full space record ref
		return SpaceURI(raw), nil
	}

	return "", fmt.Errorf("Space URI has too many path segments")
}

// Every valid SpaceURI has a valid DID in the authority position.
//
// If this SpaceURI is malformed, returns empty
func (n SpaceURI) SpaceAuthority() DID {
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

// Returns a valid NSID if there is one in the appropriate part of the path, otherwise empty.
func (n SpaceURI) SpaceType() NSID {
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

func (n SpaceURI) SpaceKey() RecordKey {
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

func (n SpaceURI) Repo() DID {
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
	// space key
	_, rest, ok = strings.Cut(rest, "/")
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

// Returns a valid NSID if there is one in the appropriate part of the path, otherwise empty.
func (n SpaceURI) Collection() NSID {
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
	// space key
	_, rest, ok = strings.Cut(rest, "/")
	if !ok {
		return ""
	}
	// repo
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

func (n SpaceURI) RecordKey() RecordKey {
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
	// space key
	_, rest, ok = strings.Cut(rest, "/")
	if !ok {
		return ""
	}
	// repo
	_, rest, ok = strings.Cut(rest, "/")
	if !ok {
		return ""
	}
	// collection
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

func (n SpaceURI) String() string {
	return string(n)
}

func (u SpaceURI) SpaceRef() SpaceRef {
	sauth := u.SpaceAuthority()
	stype := u.SpaceType()
	skey := u.SpaceKey()
	if sauth == "" || stype == "" || skey == "" {
		return ""
	}
	return SpaceRef(fmt.Sprintf("at:space/%s/%s/%s", sauth, stype, skey))
}

func (a SpaceURI) MarshalText() ([]byte, error) {
	return []byte(a.String()), nil
}

func (a *SpaceURI) UnmarshalText(text []byte) error {
	spaceuri, err := ParseSpaceURI(string(text))
	if err != nil {
		return err
	}
	*a = spaceuri
	return nil
}
