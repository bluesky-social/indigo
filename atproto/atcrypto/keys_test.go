package atcrypto

import (
	"crypto/mldsa"
	"crypto/rand"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestKeyBasics(t *testing.T) {
	assert := assert.New(t)

	// try signing/verifying a couple different message sizes. these all just get hashed.
	msg := []byte("test-message")
	midMsg := make([]byte, 13*1024)
	_, err := rand.Read(midMsg)
	assert.NoError(err)
	bigMsg := make([]byte, 16*1024*1024)
	_, err = rand.Read(bigMsg)
	assert.NoError(err)

	// private key generation and byte serialization (P-256)
	privP256, err := GeneratePrivateKeyP256()
	assert.NoError(err)
	privP256Bytes := privP256.Bytes()
	privP256FromBytes, err := ParsePrivateBytesP256(privP256Bytes)
	assert.NoError(err)
	assert.True(privP256.Equal(privP256FromBytes))
	privP256MB := privP256.Multibase()
	privP256FromMB, err := ParsePrivateMultibase(privP256MB)
	assert.NoError(err)
	assert.True(privP256.Equal(privP256FromMB))

	// private key generation and byte serialization (K-256)
	privK256, err := GeneratePrivateKeyK256()
	assert.NoError(err)
	privK256Bytes := privK256.Bytes()
	privK256FromBytes, err := ParsePrivateBytesK256(privK256Bytes)
	assert.NoError(err)
	assert.Equal(privK256, privK256FromBytes)
	privK256MB := privK256.Multibase()
	privK256FromMB, err := ParsePrivateMultibase(privK256MB)
	assert.NoError(err)
	assert.True(privK256.Equal(privK256FromMB))

	// public key byte serialization (P-256)
	pubP256, err := privP256.PublicKey()
	assert.NoError(err)
	pubP256CompBytes := pubP256.Bytes()
	pubP256FromCompBytes, err := ParsePublicBytesP256(pubP256CompBytes)
	assert.NoError(err)
	assert.True(pubP256.Equal(pubP256FromCompBytes))

	pubP256UncompBytes := pubP256.UncompressedBytes()
	pubP256FromUncompBytes, err := ParsePublicUncompressedBytesP256(pubP256UncompBytes)
	assert.NoError(err)
	assert.True(pubP256.Equal(pubP256FromUncompBytes))

	// private key generation and byte serialization (ML-DSA)
	var privMLDSAs []PrivateKey
	for _, params := range []mldsa.Parameters{mldsa.MLDSA44(), mldsa.MLDSA65(), mldsa.MLDSA87()} {
		privMLDSA, err := GeneratePrivateKeyMLDSA(params)
		assert.NoError(err)
		privMLDSAFromBytes, err := ParsePrivateBytesMLDSA(params, privMLDSA.Bytes())
		assert.NoError(err)
		assert.True(privMLDSA.Equal(privMLDSAFromBytes))
		_, err = ParsePrivateMultibase(privMLDSA.Multibase())
		assert.ErrorIs(err, ErrMLDSANotEnabled)
		privMLDSAFromMB, err := ParsePrivateMultibaseWithMLDSA(privMLDSA.Multibase())
		assert.NoError(err)
		assert.True(privMLDSA.Equal(privMLDSAFromMB))
		privMLDSAs = append(privMLDSAs, privMLDSA)
	}

	all := append([]PrivateKey{privP256, privK256}, privMLDSAs...)
	for _, priv := range all {
		pub, err := priv.PublicKey()
		assert.NoError(err)

		// public key encoding
		pubDIDKeyString := pub.DIDKey()
		pubMultibaseString := pub.Multibase()
		if _, isMLDSA := pub.(*PublicKeyMLDSA); isMLDSA {
			// ML-DSA is opt-in: the default parsers reject it
			_, err = ParsePublicDIDKey(pubDIDKeyString)
			assert.ErrorIs(err, ErrMLDSANotEnabled)
			_, err = ParsePublicMultibase(pubMultibaseString)
			assert.ErrorIs(err, ErrMLDSANotEnabled)
		} else {
			pubDK, err := ParsePublicDIDKey(pubDIDKeyString)
			assert.NoError(err)
			assert.True(pub.Equal(pubDK))

			pubMB, err := ParsePublicMultibase(pubMultibaseString)
			assert.NoError(err)
			assert.True(pub.Equal(pubMB))
		}

		pubDK, err := ParsePublicDIDKeyWithMLDSA(pubDIDKeyString)
		assert.NoError(err)
		assert.True(pub.Equal(pubDK))

		pubMB, err := ParsePublicMultibaseWithMLDSA(pubMultibaseString)
		assert.NoError(err)
		assert.True(pub.Equal(pubMB))

		// signature verification
		sig, err := priv.HashAndSign(msg)
		assert.NoError(err)
		assert.NoError(pub.HashAndVerify(msg, sig))

		midSig, err := priv.HashAndSign(midMsg)
		assert.NoError(err)
		assert.NoError(pub.HashAndVerify(midMsg, midSig))

		bigSig, err := priv.HashAndSign(bigMsg)
		assert.NoError(err)
		assert.NoError(pub.HashAndVerify(bigMsg, bigSig))
	}
}

// this does a large number of sign/verify cycles, to try and hit any bad high-S signatures
func TestLowSMany(t *testing.T) {
	assert := assert.New(t)

	msg := make([]byte, 1024)

	for range 128 {
		privP256, err := GeneratePrivateKeyP256()
		assert.NoError(err)
		privK256, err := GeneratePrivateKeyK256()
		assert.NoError(err)

		both := []PrivateKey{privP256, privK256}
		for _, priv := range both {
			pub, err := priv.PublicKey()
			assert.NoError(err)

			_, err = rand.Read(msg)
			assert.NoError(err)

			sig, err := priv.HashAndSign(msg)
			assert.NoError(err)
			err = pub.HashAndVerify(msg, sig)
			assert.NoError(err)
			// bail out early instead of looping
			if err != nil {
				break
			}
		}
	}
}

func TestKeyCompressionP256(t *testing.T) {
	assert := assert.New(t)

	priv, err := GeneratePrivateKeyP256()
	assert.NoError(err)
	privBytes := priv.Bytes()
	pub, err := priv.PublicKey()
	assert.NoError(err)
	sig, err := priv.HashAndSign([]byte("test-message"))
	assert.NoError(err)

	// P-256 key and signature sizes
	assert.Equal(32, len(privBytes))
	assert.Equal(33, len(pub.Bytes()))
	assert.Equal(65, len(pub.UncompressedBytes()))
	assert.Equal(64, len(sig))
}

func TestKeyCompressionK256(t *testing.T) {
	assert := assert.New(t)

	priv, err := GeneratePrivateKeyK256()
	assert.NoError(err)
	privBytes := priv.Bytes()
	pub, err := priv.PublicKey()
	assert.NoError(err)
	sig, err := priv.HashAndSign([]byte("test-message"))
	assert.NoError(err)

	// K-256 key and signature sizes
	assert.Equal(32, len(privBytes))
	assert.Equal(33, len(pub.Bytes()))
	assert.Equal(65, len(pub.UncompressedBytes()))
	assert.Equal(64, len(sig))
}

func TestParsePrivateMultibase(t *testing.T) {
	assert := assert.New(t)

	// these values generated by this library, not an external source
	privP256MB := "z42tvqQS5sVhaV1jLZ5P6ZKEPEbSpYavNVmT88YDYV3MEZ8D"
	privK256MB := "z3vLWgA9nXoPzxsJJafDY9BPrZd3EDWjvcCtYfrFxZ7xbMVi"

	privP256FromMB, err := ParsePrivateMultibase(privP256MB)
	assert.NoError(err)
	_, ok := privP256FromMB.(*PrivateKeyP256)
	assert.True(ok)
	assert.Equal(privP256MB, privP256FromMB.Multibase())

	privK256FromMB, err := ParsePrivateMultibase(privK256MB)
	assert.NoError(err)
	_, ok = privK256FromMB.(*PrivateKeyK256)
	assert.True(ok)
	assert.Equal(privK256MB, privK256FromMB.Multibase())

	// ML-DSA seeds from testdata/mldsa-fixtures.json, with mldsa-*-priv-seed multicodec prefixes
	privMLDSAMBs := map[string]string{
		"ML-DSA-44": "z4V7fS1a23ZQ883zBrb9BiWjzsqy1zMJSDUjGS6gM2EWpiNJ",
		"ML-DSA-65": "z4WRkNVufcuJHkKxfs4KJCQ2qPstoVpUhXXAxXcvYzzAwDhY",
		"ML-DSA-87": "z4XjqJzFKCFCTNbw9sXVQgHKfuupb1HexqZced9Akyjq3j2n",
	}
	for alg, privMB := range privMLDSAMBs {
		_, err := ParsePrivateMultibase(privMB)
		assert.ErrorIs(err, ErrMLDSANotEnabled)
		privFromMB, err := ParsePrivateMultibaseWithMLDSA(privMB)
		assert.NoError(err)
		privMLDSA, ok := privFromMB.(*PrivateKeyMLDSA)
		if assert.True(ok) {
			assert.Equal(alg, privMLDSA.Parameters().String())
		}
		assert.Equal(privMB, privFromMB.Multibase())
	}
}
