package atcrypto

import (
	"crypto/mldsa"
	"errors"
	"fmt"
	"strings"

	"github.com/mr-tron/base58"
)

// Maximum size of a multibase-encoded key to parse.
//
// This is large to support future post-quantum keys. It is a global var (not const) to allow bumping if necessary.
var MaxMultibaseStringLength = 4 * 1024

// Common interface for all the supported atproto cryptographic systems, when
// secret key material may not be directly available to be exported as bytes.
type PrivateKey interface {
	Equal(other PrivateKey) bool

	PublicKey() (PublicKey, error)

	// Hashes the raw bytes using SHA-256, then signs the digest bytes.
	// Always returns a "low-S" signature (for elliptic curve systems where that is ambiguous).
	// ML-DSA keys sign the raw bytes directly, with no pre-hash.
	HashAndSign(content []byte) ([]byte, error)
}

// Common interface for all the supported atproto cryptographic systems, when
// secret key material is directly available to be exported as bytes.
type PrivateKeyExportable interface {
	PrivateKey

	// Untyped (no multicodec) encoding of the secret key material.
	// The encoding format is curve-specific, and is generally "compact" for private keys.
	// No ASN.1 or other enclosing structure is applied to the bytes.
	Bytes() []byte

	// String serialization of the key bytes in "Multibase" format.
	Multibase() string
}

// Common interface for all the supported atproto cryptographic systems.
type PublicKey interface {
	Equal(other PublicKey) bool

	// Compact byte serialization (for elliptic curve systems where encoding is ambiguous).
	Bytes() []byte

	// Hashes the raw bytes using SHA-256, then verifies the signature of the digest bytes.
	// ML-DSA keys verify against the raw bytes directly, with no pre-hash.
	HashAndVerify(content, sig []byte) error

	// Same as HashAndVerify(), only does not require "low-S" signature. Used for, eg, JWT validation.
	HashAndVerifyLenient(content, sig []byte) error

	// String serialization of the key bytes using common parameters:
	// compressed byte serialization; multicode varint code prefix; base58btc
	// string encoding ("z" prefix)
	Multibase() string

	// String serialization of the key bytes as a did:key.
	DIDKey() string

	// Non-compact byte serialization (for elliptic curve systems where
	// encoding is ambiguous)
	//
	// This is not used frequently, or directly in atproto, but some
	// serializations and encodings require it.
	//
	// For systems with no compressed/uncompressed distinction, returns the same
	// value as Bytes().
	UncompressedBytes() []byte

	// Serialization as JWK struct (which can be marshalled to JSON)
	JWK() (*JWK, error)
}

var ErrInvalidSignature = errors.New("cryptographic signature invalid")

/*
// quick code to verify varint byte conversion (https://play.golang.com/):
import  (
	"encoding/binary"
	"fmt"
)
buf := make([]byte, binary.MaxVarintLen64)
for _, x := range []uint64{0xE7, 0x1200, 0x1306, 0x1301, 0x1210, 0x1211, 0x1212, 0x131a, 0x131b, 0x131c} {
	n := binary.PutUvarint(buf, x)
	fmt.Printf("%x -> %x\n", x, buf[:n])
}
*/

// Returned (wrapped) by [ParsePrivateMultibase], [ParsePublicMultibase], and [ParsePublicDIDKey] when the input is an ML-DSA key. ML-DSA is not part of the atproto cryptography specification, so those parsers do not accept it. Use [ParsePrivateMultibaseWithMLDSA], [ParsePublicMultibaseWithMLDSA], or [ParsePublicDIDKeyWithMLDSA] to accept ML-DSA keys.
var ErrMLDSANotEnabled = errors.New("crypto: ML-DSA keys are not accepted by default")

// Loads a private key from multibase string encoding, with multicodec indicating the key type.
//
// Only atproto key types (P-256 and K-256) are accepted. ML-DSA keys return an error wrapping [ErrMLDSANotEnabled]; see [ParsePrivateMultibaseWithMLDSA].
func ParsePrivateMultibase(encoded string) (PrivateKeyExportable, error) {
	return parsePrivateMultibase(encoded, false)
}

// Loads a private key from multibase string encoding, like [ParsePrivateMultibase], and also accepts ML-DSA keys.
func ParsePrivateMultibaseWithMLDSA(encoded string) (PrivateKeyExportable, error) {
	return parsePrivateMultibase(encoded, true)
}

func parsePrivateMultibase(encoded string, allowMLDSA bool) (PrivateKeyExportable, error) {
	if len(encoded) < 2 || encoded[0] != 'z' {
		return nil, fmt.Errorf("crypto: not a multibase base58btc string")
	}
	if len(encoded) > MaxMultibaseStringLength {
		return nil, fmt.Errorf("crypto: multibase private key string too long (%d)", len(encoded))
	}
	data, err := base58.Decode(encoded[1:])
	if err != nil {
		return nil, fmt.Errorf("crypto: not a multibase base58btc string")
	}
	if len(data) < 3 {
		return nil, fmt.Errorf("crypto: multibase key was too short")
	}
	if data[0] == 0x86 && data[1] == 0x26 {
		// multicodec p256-priv, code 0x1306, varint-encoded bytes: [0x86, 0x26]
		return ParsePrivateBytesP256(data[2:])
	} else if data[0] == 0x81 && data[1] == 0x26 {
		// multicodec secp256k1-priv, code 0x1301, varint-encoded bytes: [0x81, 0x26]
		return ParsePrivateBytesK256(data[2:])
	}
	var params mldsa.Parameters
	if data[0] == 0x9A && data[1] == 0x26 {
		// multicodec mldsa-44-priv-seed, code 0x131a, varint-encoded bytes: [0x9A, 0x26]
		params = mldsa.MLDSA44()
	} else if data[0] == 0x9B && data[1] == 0x26 {
		// multicodec mldsa-65-priv-seed, code 0x131b, varint-encoded bytes: [0x9B, 0x26]
		params = mldsa.MLDSA65()
	} else if data[0] == 0x9C && data[1] == 0x26 {
		// multicodec mldsa-87-priv-seed, code 0x131c, varint-encoded bytes: [0x9C, 0x26]
		params = mldsa.MLDSA87()
	} else {
		return nil, fmt.Errorf("unsupported atproto key type (unknown multicodec prefix)")
	}
	if !allowMLDSA {
		return nil, fmt.Errorf("%w (%s private key); use ParsePrivateMultibaseWithMLDSA", ErrMLDSANotEnabled, params)
	}
	return ParsePrivateBytesMLDSA(params, data[2:])
}

// Loads a public key from multibase string encoding, with multicodec indicating the key type.
//
// Only atproto key types (P-256 and K-256) are accepted. ML-DSA keys return an error wrapping [ErrMLDSANotEnabled]; see [ParsePublicMultibaseWithMLDSA].
func ParsePublicMultibase(encoded string) (PublicKey, error) {
	return parsePublicMultibase(encoded, false)
}

// Loads a public key from multibase string encoding, like [ParsePublicMultibase], and also accepts ML-DSA keys.
func ParsePublicMultibaseWithMLDSA(encoded string) (PublicKey, error) {
	return parsePublicMultibase(encoded, true)
}

func parsePublicMultibase(encoded string, allowMLDSA bool) (PublicKey, error) {
	if len(encoded) < 2 || encoded[0] != 'z' {
		return nil, fmt.Errorf("crypto: not a multibase base58btc string")
	}
	if len(encoded) > MaxMultibaseStringLength {
		return nil, fmt.Errorf("crypto: multibase public key string too long (%d)", len(encoded))
	}
	data, err := base58.Decode(encoded[1:])
	if err != nil {
		return nil, fmt.Errorf("crypto: not a multibase base58btc string")
	}
	if len(data) < 3 {
		return nil, fmt.Errorf("crypto: multibase key was too short")
	}
	if data[0] == 0x80 && data[1] == 0x24 {
		// multicodec p256-pub, code 0x1200, varint-encoded bytes: [0x80, 0x24]
		return ParsePublicBytesP256(data[2:])
	} else if data[0] == 0xE7 && data[1] == 0x01 {
		// multicodec secp256k1-pub, code 0xE7, varint bytes: [0xE7, 0x01]
		return ParsePublicBytesK256(data[2:])
	}
	var params mldsa.Parameters
	if data[0] == 0x90 && data[1] == 0x24 {
		// multicodec mldsa-44-pub, code 0x1210, varint-encoded bytes: [0x90, 0x24]
		params = mldsa.MLDSA44()
	} else if data[0] == 0x91 && data[1] == 0x24 {
		// multicodec mldsa-65-pub, code 0x1211, varint-encoded bytes: [0x91, 0x24]
		params = mldsa.MLDSA65()
	} else if data[0] == 0x92 && data[1] == 0x24 {
		// multicodec mldsa-87-pub, code 0x1212, varint-encoded bytes: [0x92, 0x24]
		params = mldsa.MLDSA87()
	} else {
		return nil, fmt.Errorf("unsupported atproto key type (unknown multicodec prefix)")
	}
	if !allowMLDSA {
		return nil, fmt.Errorf("%w (%s public key); use ParsePublicMultibaseWithMLDSA or ParsePublicDIDKeyWithMLDSA", ErrMLDSANotEnabled, params)
	}
	return ParsePublicBytesMLDSA(params, data[2:])
}

// Loads a [PublicKey] from did:key string serialization.
//
// The did:key format encodes the key type. Only atproto key types (P-256 and K-256) are accepted. ML-DSA keys return an error wrapping [ErrMLDSANotEnabled]; see [ParsePublicDIDKeyWithMLDSA].
func ParsePublicDIDKey(didKey string) (PublicKey, error) {
	mb, err := didKeyMultibase(didKey)
	if err != nil {
		return nil, err
	}
	return parsePublicMultibase(mb, false)
}

// Loads a [PublicKey] from did:key string serialization, like [ParsePublicDIDKey], and also accepts ML-DSA keys.
func ParsePublicDIDKeyWithMLDSA(didKey string) (PublicKey, error) {
	mb, err := didKeyMultibase(didKey)
	if err != nil {
		return nil, err
	}
	return parsePublicMultibase(mb, true)
}

func didKeyMultibase(didKey string) (string, error) {
	if !strings.HasPrefix(didKey, "did:key:z") {
		return "", fmt.Errorf("string is not a DID key: %s", didKey)
	}
	return strings.TrimPrefix(didKey, "did:key:"), nil
}
