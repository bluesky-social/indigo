package mst

import (
	"context"
	"errors"
	"fmt"

	bf "github.com/ipfs/go-block-format"
	"github.com/ipfs/go-cid"
	blockstore "github.com/ipfs/go-ipfs-blockstore"
	ipld "github.com/ipfs/go-ipld-format"
)

// subset of Blockstore that we actually need
type MSTBlockSource interface {
	Get(ctx context.Context, cid cid.Cid) (bf.Block, error)
}

var ErrBlockNotFound = errors.New("block data not found in store")

// Interface for fetching node CBOR data.
type BlockReader interface {
	Get(ctx context.Context, c cid.Cid) ([]byte, error)
}

// Interface for writing node CBOR data.
type BlockWriter interface {
	Put(ctx context.Context, c cid.Cid, b []byte) error
}

// compatibility wrapper for legacy IPFS/IPLD blockstore interface
type bsWrapper struct {
	bs blockstore.Blockstore
}

func newBlockstoreWrapper(bs blockstore.Blockstore) *bsWrapper {
	return &bsWrapper{bs: bs}
}

func (w *bsWrapper) Put(ctx context.Context, c cid.Cid, b []byte) error {
	block, err := bf.NewBlockWithCid(b, c)
	if err != nil {
		return err
	}
	if err := w.bs.Put(ctx, block); err != nil {
		return err
	}
	return nil
}

// compatibility wrapper for legacy MSTBlockSource
type mbsWrapper struct {
	mbs MSTBlockSource
}

func newMBSWrapper(mbs MSTBlockSource) *mbsWrapper {
	return &mbsWrapper{mbs: mbs}
}

func (r *mbsWrapper) Get(ctx context.Context, c cid.Cid) ([]byte, error) {
	block, err := r.mbs.Get(ctx, c)
	if err != nil {
		if ipld.IsNotFound(err) {
			return nil, fmt.Errorf("%w: %w", ErrBlockNotFound, err)
		}
		return nil, err
	}
	return block.RawData(), nil
}
