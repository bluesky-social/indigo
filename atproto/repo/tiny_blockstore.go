package repo

import (
	"context"

	"github.com/bluesky-social/indigo/atproto/repo/mst"

	"github.com/ipfs/go-cid"
)

type TinyBlockstore struct {
	blocks map[string][]byte
}

func NewTinyBlockstore() *TinyBlockstore {
	return &TinyBlockstore{blocks: make(map[string][]byte, 20)}
}

func (tb *TinyBlockstore) Put(_ context.Context, c cid.Cid, b []byte) error {
	key := c.KeyString()
	tb.blocks[key] = b
	return nil
}

func (tb *TinyBlockstore) Get(_ context.Context, c cid.Cid) ([]byte, error) {
	key := c.KeyString()
	block, found := tb.blocks[key]
	if found {
		return block, nil
	}
	return nil, mst.ErrBlockNotFound
}
