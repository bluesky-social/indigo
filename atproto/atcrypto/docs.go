// Package atcrypto provides cryptographic keys and operations, as used in atproto (the protocol)
//
// This package attempts to abstract away the specific curves, compressions, signature variations, and other implementation details. The goal is to provide as few knobs and options as possible when working with this library. Use of cryptography in atproto is specified in https://atproto.com/specs/cryptography.
//
// The currently supported key types are:
//
//   - P-256/secp256r1, internally implemented using golang's stdlib cryptographic library
//   - K-256/secp256r1, internally implemented using https://gitlab.com/yawning/secp256k1-voi
//   - ML-DSA (FIPS 204) post-quantum signatures, with the ML-DSA-44, ML-DSA-65, or ML-DSA-87 parameter set, internally implemented using golang's stdlib cryptographic library
//
// "Low-S" signatures are enforced for both elliptic curve key types, both when creating signatures and during verification, as required by the atproto specification.
//
// ML-DSA is not part of the atproto cryptography specification, and support is opt-in. The generic parsers ([ParsePublicDIDKey], [ParsePublicMultibase], [ParsePrivateMultibase]) accept only P-256 and K-256 keys, and return an error wrapping [ErrMLDSANotEnabled] for ML-DSA keys. To accept ML-DSA keys as well, use [ParsePublicDIDKeyWithMLDSA], [ParsePublicMultibaseWithMLDSA], or [ParsePrivateMultibaseWithMLDSA], or the type-specific [ParsePublicBytesMLDSA] and [ParsePrivateBytesMLDSA].
//
// ML-DSA keys differ from the elliptic curve key types in a few ways. The HashAndSign and HashAndVerify methods sign and verify the content bytes directly ("pure" ML-DSA with an empty context string), with no SHA-256 pre-hash. ML-DSA signatures have no "low-S" malleability, so strict and lenient verification are identical. Private keys are serialized as the 32-byte FIPS 204 seed. The Parameters().String() method returns the FIPS 204 parameter set name (eg, "ML-DSA-44"), which is also the JOSE "alg" name. JWK serialization is not supported. The did:key strings for ML-DSA-65 and ML-DSA-87 are longer than the 2048 characters allowed for a DID by the syntax package, so they work as key references but not as account DIDs. ML-DSA is not available when building with the FIPS 140-3 Go Cryptographic Module v1.0.0, in which case parsing or generating ML-DSA keys returns an error.
package atcrypto
