package lthash

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"lukechampine.com/blake3"
)

// The size in bytes of [Hash] binary state representation.
const StateSize = 2048

// this argument to the blake3.New() initializer seems to be arbitrary because we are using XOF mode
const blake3Size = 64

// Hash maintains the incremental LtHash state for a multiset of byte elements
// using 1024 little-endian 16-bit lanes and BLAKE3 XOF.
//
// Hash is not safe for concurrent use; callers must synchronize concurrent
// reads and mutations externally. Hash is also not safe to copy naively (the
// struct has pointer fields).
//
// Do not compare Hash structs directly; instead use [Hash.Equals].
type Hash struct {
	_      [0]func() // prevent '==' comparison (won't compile); use h.Equal(other) instead
	lanes  [2048]byte
	xofbuf [2048]byte
	hasher *blake3.Hasher
}

// New initializes an empty [Hash].
func New() *Hash {
	return &Hash{
		hasher: blake3.New(blake3Size, nil),
	}
}

// Load initializes a [Hash] from existing (exported) state.
func Load(state [2048]byte) *Hash {
	h := New()
	h.lanes = state
	return h
}

// Bytes exports the current hash state (lanes).
func (h *Hash) Bytes() [2048]byte {
	return h.lanes
}

// UnmarshalBinary implements the [encoding.BinaryUnmarshaler] interface.
func (h *Hash) UnmarshalBinary(b []byte) error {
	if len(b) != StateSize {
		return fmt.Errorf("wrong binary size for lthash.Hash state: %d != %d", len(b), StateSize)
	}
	copy(h.lanes[:], b[0:2048])
	return nil
}

// MarshalBinary implements the [encoding.BinaryMarshaler] interface using [Hash.Bytes]. It never returns an error.
//
// Note that this method has a pointer receiver.
func (h *Hash) MarshalBinary() ([]byte, error) {
	b := h.lanes
	return b[:], nil
}

// Add incorporates elem into the hash state.
// Adding the same element multiple times accumulates each occurrence.
func (h *Hash) Add(elem []byte) {
	h.hashElem(elem)
	for i := 0; i < 2048; i += 2 {
		lane := h.lanes[i : i+2]
		update := binary.LittleEndian.Uint16(lane) + binary.LittleEndian.Uint16(h.xofbuf[i:i+2])
		binary.LittleEndian.PutUint16(lane, update)
	}
}

// Remove removes elem from the hash state, reversing a prior [Hash.Add].
// It does not track membership; removing an element that was never added still mutates the state.
func (h *Hash) Remove(elem []byte) {
	h.hashElem(elem)
	for i := 0; i < 2048; i += 2 {
		lane := h.lanes[i : i+2]
		update := binary.LittleEndian.Uint16(lane) - binary.LittleEndian.Uint16(h.xofbuf[i:i+2])
		binary.LittleEndian.PutUint16(lane, update)
	}
}

// Equal checks if the state (lanes) match those of another Hash
func (h *Hash) Equal(other *Hash) bool {
	return h.lanes == other.lanes
}

// Sum256 returns the SHA-256 (256 bit output) hash of the current lane state as bytes.
func (h *Hash) Sum256() [32]byte {
	return sha256.Sum256(h.lanes[:])
}

// Updates h.xofbuf with the blake3 extended hash output (XOF) of the input element bytes.
func (h *Hash) hashElem(elem []byte) {

	// defensively/redundantly check for nil condition
	if h.hasher == nil {
		h.hasher = blake3.New(blake3Size, nil)
	}

	h.hasher.Reset()

	// safe to ignore Write() return values here: the hash.Hash interface requires that Write (io.Writer) never returns an error, and always returns n as the size of input
	h.hasher.Write(elem)

	// safe to ignore Read() return values here: xof.Read() is guaranteed to succeed up to 2^64 bytes, and we are reading only a couple kilobytes
	// The blake3 implementation internally uses parallelization (WaitGroup) for XOF reads over 1024 bytes. That is inefficient for small reads, so do two partial reads instead.
	xof := h.hasher.XOF()
	xof.Read(h.xofbuf[0:1024])
	xof.Read(h.xofbuf[1024:2048])
}
