package mst

import (
	"context"
	"errors"

	"github.com/ipfs/go-cid"
)

var ErrBlockNotFound = errors.New("block data not found in store")

// Interface for fetching node CBOR data.
type BlockReader interface {
	Get(ctx context.Context, c cid.Cid) ([]byte, error)
}

// Interface for writing node CBOR data.
type BlockWriter interface {
	Put(ctx context.Context, c cid.Cid, b []byte) error
}
