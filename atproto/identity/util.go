package identity

import (
	"io"
	"fmt"
)

// helper to avoid truncated bodies with `io.LimitReader`. does not drain the remaining bytes (could be an adversarial unbounded body)
func readAllLimited(r io.Reader, limit int64) ([]byte, error) {
	if limit < 1 {
		return nil, fmt.Errorf("invalid read limit: %d bytes", limit)
	}
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("exceeded size limit (%d bytes)", limit)
	}
	return b, nil
}
