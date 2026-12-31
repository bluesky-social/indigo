package atcrypto

import (
	"crypto/mldsa"
	"crypto/rand"
	"fmt"

	"github.com/mr-tron/base58"
)

// Implements the [PrivateKeyExportable] and [PrivateKey] interfaces for the ML-DSA (FIPS 204) post-quantum signature scheme, with the ML-DSA-44, ML-DSA-65, or ML-DSA-87 parameter set.
// Secret key material is naively stored in memory.
type PrivateKeyMLDSA struct {
	privMLDSA *mldsa.PrivateKey
}

// Implements the [PublicKey] interface for the ML-DSA (FIPS 204) post-quantum signature scheme, with the ML-DSA-44, ML-DSA-65, or ML-DSA-87 parameter set.
type PublicKeyMLDSA struct {
	pubMLDSA *mldsa.PublicKey
}

var _ PrivateKey = (*PrivateKeyMLDSA)(nil)
var _ PrivateKeyExportable = (*PrivateKeyMLDSA)(nil)
var _ PublicKey = (*PublicKeyMLDSA)(nil)

// Returns the varint-encoded multicodec prefixes for public keys and private key seeds of the given ML-DSA parameter set.
func mldsaMulticodecs(params mldsa.Parameters) (pub, priv []byte, err error) {
	switch params {
	case mldsa.MLDSA44():
		// multicodec mldsa-44-pub, code 0x1210; mldsa-44-priv-seed, code 0x131a
		return []byte{0x90, 0x24}, []byte{0x9A, 0x26}, nil
	case mldsa.MLDSA65():
		// multicodec mldsa-65-pub, code 0x1211; mldsa-65-priv-seed, code 0x131b
		return []byte{0x91, 0x24}, []byte{0x9B, 0x26}, nil
	case mldsa.MLDSA87():
		// multicodec mldsa-87-pub, code 0x1212; mldsa-87-priv-seed, code 0x131c
		return []byte{0x92, 0x24}, []byte{0x9C, 0x26}, nil
	default:
		return nil, nil, fmt.Errorf("unsupported ML-DSA parameter set")
	}
}

// Creates a secure new cryptographic key from scratch, with the indicated ML-DSA parameter set (eg, [mldsa.MLDSA44]).
func GeneratePrivateKeyMLDSA(params mldsa.Parameters) (*PrivateKeyMLDSA, error) {
	if _, _, err := mldsaMulticodecs(params); err != nil {
		return nil, err
	}
	sk, err := mldsa.GenerateKey(params)
	if err != nil {
		return nil, fmt.Errorf("%s key generation failed: %w", params, err)
	}
	return &PrivateKeyMLDSA{privMLDSA: sk}, nil
}

// Loads a [PrivateKeyMLDSA] from raw bytes, as exported by the PrivateKeyMLDSA.Bytes method. This is the 32-byte FIPS 204 private key seed.
//
// Calling code needs to know the key type (including parameter set) ahead of time, and must remove any string encoding (hex encoding, base64, etc) before calling this function.
func ParsePrivateBytesMLDSA(params mldsa.Parameters, data []byte) (*PrivateKeyMLDSA, error) {
	if _, _, err := mldsaMulticodecs(params); err != nil {
		return nil, err
	}
	sk, err := mldsa.NewPrivateKey(params, data)
	if err != nil {
		return nil, fmt.Errorf("invalid %s private key: %w", params, err)
	}
	return &PrivateKeyMLDSA{privMLDSA: sk}, nil
}

// The ML-DSA parameter set of this key.
func (k *PrivateKeyMLDSA) Parameters() mldsa.Parameters {
	return k.privMLDSA.PublicKey().Parameters()
}

// Checks if the two private keys are the same. Note that the naive == operator does not work for most equality checks.
func (k *PrivateKeyMLDSA) Equal(other PrivateKey) bool {
	otherMLDSA, ok := other.(*PrivateKeyMLDSA)
	if ok {
		return k.privMLDSA.Equal(otherMLDSA.privMLDSA)
	}
	return false
}

// Serializes the secret key material in to a raw binary format, which can be parsed by [ParsePrivateBytesMLDSA].
//
// For ML-DSA, this is the 32-byte FIPS 204 private key seed, for all parameter sets. The parameter set is not included.
func (k *PrivateKeyMLDSA) Bytes() []byte {
	return k.privMLDSA.Bytes()
}

// Multibase string encoding of the private key seed, including a multicodec indicator for the parameter set
func (k *PrivateKeyMLDSA) Multibase() string {
	_, prefix, _ := mldsaMulticodecs(k.Parameters())
	kbytes := append(prefix, k.Bytes()...)
	return "z" + base58.Encode(kbytes)
}

// Outputs the [PublicKey] corresponding to this [PrivateKeyMLDSA]; it will be a [PublicKeyMLDSA].
func (k *PrivateKeyMLDSA) PublicKey() (PublicKey, error) {
	return &PublicKeyMLDSA{pubMLDSA: k.privMLDSA.PublicKey()}, nil
}

// Signs the raw bytes, returning a binary signature.
//
// Despite the method name, the content is NOT hashed first: this is "pure" ML-DSA (not HashML-DSA) over the content bytes as given, with an empty context string. The method name comes from the [PrivateKey] interface.
//
// Signatures are "hedged" (randomized). Calling code is responsible for any string encoding of signatures (eg, hex or base64). The signature length depends on the parameter set: 2420 bytes for ML-DSA-44, 3309 for ML-DSA-65, and 4627 for ML-DSA-87.
func (k *PrivateKeyMLDSA) HashAndSign(content []byte) ([]byte, error) {
	sig, err := k.privMLDSA.Sign(rand.Reader, content, nil)
	if err != nil {
		return nil, fmt.Errorf("crypto error signing with %s private key: %w", k.Parameters(), err)
	}
	return sig, nil
}

// Same as HashAndSign(), only the signature is deterministic (the FIPS 204 deterministic variant) instead of hedged.
//
// Signatures from either method verify the same way. Hedged signing is preferred unless reproducible output is needed, eg for test vectors.
func (k *PrivateKeyMLDSA) SignDeterministic(content []byte) ([]byte, error) {
	sig, err := k.privMLDSA.SignDeterministic(content, nil)
	if err != nil {
		return nil, fmt.Errorf("crypto error signing with %s private key: %w", k.Parameters(), err)
	}
	return sig, nil
}

// Loads a [PublicKeyMLDSA] from raw bytes, as exported by the PublicKey.Bytes method. This is the FIPS 204 public key encoding.
//
// Calling code needs to know the key type (including parameter set) ahead of time, and must remove any string encoding (hex encoding, base64, etc) before calling this function.
func ParsePublicBytesMLDSA(params mldsa.Parameters, data []byte) (*PublicKeyMLDSA, error) {
	if _, _, err := mldsaMulticodecs(params); err != nil {
		return nil, err
	}
	if len(data) != params.PublicKeySize() {
		return nil, fmt.Errorf("invalid %s public key: expected %d bytes, got %d", params, params.PublicKeySize(), len(data))
	}
	pk, err := mldsa.NewPublicKey(params, data)
	if err != nil {
		return nil, fmt.Errorf("invalid %s public key: %w", params, err)
	}
	return &PublicKeyMLDSA{pubMLDSA: pk}, nil
}

// The ML-DSA parameter set of this key.
func (k *PublicKeyMLDSA) Parameters() mldsa.Parameters {
	return k.pubMLDSA.Parameters()
}

// Checks if the two public keys are the same. Note that the naive == operator does not work for most equality checks.
func (k *PublicKeyMLDSA) Equal(other PublicKey) bool {
	otherMLDSA, ok := other.(*PublicKeyMLDSA)
	if ok {
		return k.pubMLDSA.Equal(otherMLDSA.pubMLDSA)
	}
	return false
}

// Serializes the key in to the FIPS 204 public key encoding.
func (k *PublicKeyMLDSA) Bytes() []byte {
	return k.pubMLDSA.Bytes()
}

// ML-DSA has no compressed/uncompressed distinction; returns the same value as Bytes().
func (k *PublicKeyMLDSA) UncompressedBytes() []byte {
	return k.Bytes()
}

// Verifies the signature against the raw bytes, returning `nil` for valid signatures, or an error for any failure.
//
// Despite the method name, the content is NOT hashed first: this is "pure" ML-DSA (not HashML-DSA) over the content bytes as given, with an empty context string. The method name comes from the [PublicKey] interface.
//
// Calling code is responsible for any string decoding of signatures (eg, hex or base64) before calling this function. Signatures must be the exact length for the parameter set.
//
// ML-DSA signatures do not have the "low-S" malleability issue of ECDSA, so this method and HashAndVerifyLenient() are identical.
func (k *PublicKeyMLDSA) HashAndVerify(content, sig []byte) error {
	if len(sig) != k.Parameters().SignatureSize() {
		return ErrInvalidSignature
	}
	if err := mldsa.Verify(k.pubMLDSA, content, sig, nil); err != nil {
		return ErrInvalidSignature
	}
	return nil
}

// Same as HashAndVerify(). ML-DSA has no "low-S" requirement to relax.
func (k *PublicKeyMLDSA) HashAndVerifyLenient(content, sig []byte) error {
	return k.HashAndVerify(content, sig)
}

// Multibase string encoding of the public key, including a multicodec indicator for the parameter set
func (k *PublicKeyMLDSA) Multibase() string {
	prefix, _, _ := mldsaMulticodecs(k.Parameters())
	kbytes := append(prefix, k.Bytes()...)
	return "z" + base58.Encode(kbytes)
}

// did:key string encoding of the public key:
//
//   - FIPS 204 public key encoding
//   - prefix with appropriate parameter set multicodec bytes
//   - encode bytes with base58btc
//   - add "z" prefix to indicate encoding
//   - add "did:key:" prefix
func (k *PublicKeyMLDSA) DIDKey() string {
	return "did:key:" + k.Multibase()
}
