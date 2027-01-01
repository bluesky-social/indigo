package syntax

import (
	"errors"
	"fmt"
	"strings"
)

// Parses an atproto repo path string in to "collection" (NSID) and record key parts.
//
// Does not return partial success: either both collection and record key are complete (and error is nil), or both are empty string (and error is not nil)
func ParseRepoPath(raw string) (NSID, RecordKey, error) {
	if raw == "" {
		return "", "", errors.New("expected repo path, got empty string")
	}

	collection, rest, ok := strings.Cut(raw, "/")
	if !ok {
		return "", "", errors.New("invalid repo path, missing delimeter")
	}

	nsid, err := ParseNSID(collection)
	if err != nil {
		return "", "", fmt.Errorf("collection part of path not a valid NSID: %w", err)
	}
	rkey, err := ParseRecordKey(rest)
	if err != nil {
		return "", "", fmt.Errorf("record key part of path not valid: %w", err)
	}
	return nsid, rkey, nil
}
