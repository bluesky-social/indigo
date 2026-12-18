package repo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/bluesky-social/indigo/atproto/repo/mst"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"github.com/bluesky-social/indigo/dasl/car"

	daslcid "github.com/hyphacoop/go-dasl/cid"
	"github.com/ipfs/go-cid"
	"github.com/multiformats/go-multihash"
)

var ErrNoRoot = errors.New("CAR file missing root CID")
var ErrNoCommit = errors.New("no commit")

func LoadRepoFromCAR(ctx context.Context, r io.Reader) (*Commit, *Repo, error) {

	bs := NewTinyBlockstore()

	// default block size limit is 5 MByte
	cr := car.NewReader(r)

	hdr, err := cr.Header()
	if err != nil {
		return nil, nil, err
	}

	if hdr.Version != 1 {
		return nil, nil, fmt.Errorf("unsupported CAR file version: %d", hdr.Version)
	}
	if len(hdr.Roots) < 1 {
		return nil, nil, fmt.Errorf("CAR file missing root CID")
	}
	commitCID, err := transmuteCID(hdr.Roots[0])
	if err != nil {
		return nil, nil, err
	}
	if err := validateCIDType(commitCID); err != nil {
		return nil, nil, err
	}

	for cr.Scan() {
		c, err := transmuteCID(cr.CID())
		if err != nil {
			return nil, nil, err
		}
		b := cr.Data()
		blk := make([]byte, len(b))
		copy(blk, b)

		if err := validateCIDType(c); err != nil {
			return nil, nil, err
		}

		if err := bs.Put(ctx, c, blk); err != nil {
			return nil, nil, err
		}
	}
	if err := cr.Err(); err != nil {
		return nil, nil, err
	}

	commitBytes, err := bs.Get(ctx, commitCID)
	if err != nil {
		return nil, nil, fmt.Errorf("reading commit block from CAR file: %w", err)
	}

	var commit Commit
	if err := commit.UnmarshalCBOR(bytes.NewReader(commitBytes)); err != nil {
		return nil, nil, fmt.Errorf("parsing commit block from CAR file: %w", err)
	}
	if err := commit.VerifyStructure(); err != nil {
		return nil, nil, fmt.Errorf("parsing commit block from CAR file: %w", err)
	}

	tree, err := mst.LoadTreeFromStore(ctx, bs, commit.Data)
	if err != nil {
		return nil, nil, fmt.Errorf("reading MST from CAR file: %w", err)
	}
	clk := syntax.ClockFromTID(syntax.TID(commit.Rev))
	repo := Repo{
		DID:         syntax.DID(commit.DID), // NOTE: VerifyStructure() already checked DID syntax
		Clock:       &clk,
		MST:         *tree,
		RecordStore: bs, // TODO: put just records in a smaller blockstore?
	}
	return &commit, &repo, nil
}

// LoadCommitFromCAR is like LoadRepoFromCAR() but filters to only return the commit object.
// Also returns the commit CID.
func LoadCommitFromCAR(ctx context.Context, r io.Reader) (*Commit, *cid.Cid, error) {
	cr := car.NewReader(r)
	hdr, err := cr.Header()
	if err != nil {
		return nil, nil, err
	}
	if hdr.Version != 1 {
		return nil, nil, fmt.Errorf("unsupported CAR file version: %d", hdr.Version)
	}
	if len(hdr.Roots) < 1 {
		return nil, nil, ErrNoRoot
	}
	commitCID, err := transmuteCID(hdr.Roots[0])
	if err != nil {
		return nil, nil, err
	}
	if err := validateCIDType(commitCID); err != nil {
		return nil, nil, err
	}

	var commitBytes []byte
	for cr.Scan() {
		c, err := transmuteCID(cr.CID())
		if err != nil {
			return nil, nil, err
		}
		blk := cr.Data()

		if c.Equals(commitCID) {
			commitBytes = blk
			break
		}
	}
	if err := cr.Err(); err != nil {
		return nil, nil, err
	}
	if commitBytes == nil {
		return nil, nil, ErrNoCommit
	}
	var commit Commit
	if err := commit.UnmarshalCBOR(bytes.NewReader(commitBytes)); err != nil {
		return nil, nil, fmt.Errorf("parsing commit block from CAR file: %w", err)
	}
	if err := commit.VerifyStructure(); err != nil {
		return nil, nil, fmt.Errorf("parsing commit block from CAR file: %w", err)
	}
	return &commit, &commitCID, nil
}

func transmuteCID(c daslcid.Cid) (cid.Cid, error) {
	_, out, err := cid.CidFromBytes(c.Bytes())
	return out, err
}

// all atproto CAR CIDs must be "blessed" type: CIDv1 with SHA-256
func validateCIDType(c cid.Cid) error {
	p := c.Prefix()
	if p.Version != 1 || p.MhType != multihash.SHA2_256 || p.MhLength != 32 {
		return fmt.Errorf("unsupported CID type: %s", c)
	}
	return nil
}
