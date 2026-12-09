package atcrypto

import (
	"crypto/mldsa"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/mr-tron/base58"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type MLDSAFixtures struct {
	Vectors []struct {
		Algorithm         string `json:"algorithm"`
		Seed              string `json:"seed"`
		PublicKeyDID      string `json:"publicKeyDid"`
		Message           string `json:"message"`
		Signature         string `json:"signature"`
		InvalidSignatures []struct {
			Description string `json:"description"`
			Signature   string `json:"signature"`
		} `json:"invalidSignatures"`
	} `json:"vectors"`
}

func mustHex(t *testing.T, s string) []byte {
	b, err := hex.DecodeString(s)
	require.NoError(t, err)
	return b
}

func TestMLDSAFixtures(t *testing.T) {
	fixBytes, err := os.ReadFile("testdata/mldsa-fixtures.json")
	require.NoError(t, err)
	var fixtures MLDSAFixtures
	require.NoError(t, json.Unmarshal(fixBytes, &fixtures))
	require.Len(t, fixtures.Vectors, 3)

	for _, row := range fixtures.Vectors {
		t.Run(row.Algorithm, func(t *testing.T) {
			assert := assert.New(t)
			seed := mustHex(t, row.Seed)
			msg := mustHex(t, row.Message)
			sig := mustHex(t, row.Signature)

			// ML-DSA is opt-in: the default parser rejects it, and names the opt-in
			_, err := ParsePublicDIDKey(row.PublicKeyDID)
			assert.ErrorIs(err, ErrMLDSANotEnabled)
			assert.ErrorContains(err, "ParsePublicDIDKeyWithMLDSA")

			pub, err := ParsePublicDIDKeyWithMLDSA(row.PublicKeyDID)
			require.NoError(t, err)
			pubMLDSA, ok := pub.(*PublicKeyMLDSA)
			require.True(t, ok)
			assert.Equal(row.Algorithm, pubMLDSA.Parameters().String())
			assert.Equal(row.PublicKeyDID, pub.DIDKey())

			priv, err := ParsePrivateBytesMLDSA(pubMLDSA.Parameters(), seed)
			require.NoError(t, err)
			assert.Equal(seed, priv.Bytes())
			privPub, err := priv.PublicKey()
			assert.NoError(err)
			assert.True(pub.Equal(privPub))

			detSig, err := priv.SignDeterministic(msg)
			assert.NoError(err)
			assert.Equal(sig, detSig)

			assert.NoError(pub.HashAndVerify(msg, sig))
			assert.NoError(pub.HashAndVerifyLenient(msg, sig))
			for _, inv := range row.InvalidSignatures {
				invSig := mustHex(t, inv.Signature)
				assert.ErrorIs(pub.HashAndVerify(msg, invSig), ErrInvalidSignature, inv.Description)
				assert.ErrorIs(pub.HashAndVerifyLenient(msg, invSig), ErrInvalidSignature, inv.Description)
			}
		})
	}
}

func TestMLDSAParseErrors(t *testing.T) {
	assert := assert.New(t)

	priv, err := ParsePrivateBytesMLDSA(mldsa.MLDSA44(), make([]byte, 32))
	require.NoError(t, err)
	pub, err := priv.PublicKey()
	require.NoError(t, err)
	pubBytes := pub.Bytes()

	_, err = ParsePrivateBytesMLDSA(mldsa.MLDSA44(), make([]byte, 31))
	assert.Error(err)
	_, err = ParsePrivateBytesMLDSA(mldsa.MLDSA44(), make([]byte, 33))
	assert.Error(err)
	_, err = GeneratePrivateKeyMLDSA(mldsa.Parameters{})
	assert.Error(err)

	_, err = ParsePublicMultibaseWithMLDSA("z" + base58.Encode(append([]byte{0x90, 0x24}, pubBytes...)))
	assert.NoError(err)
	for _, data := range [][]byte{
		// key truncated, and extended
		append([]byte{0x90, 0x24}, pubBytes[:len(pubBytes)-1]...),
		append(append([]byte{0x90, 0x24}, pubBytes...), 0x00),
		// ML-DSA-44 key with ML-DSA-65 multicodec
		append([]byte{0x91, 0x24}, pubBytes...),
		// non-minimal varint encoding of 0x1210
		append([]byte{0x90, 0xA4, 0x00}, pubBytes...),
	} {
		_, err := ParsePublicMultibaseWithMLDSA("z" + base58.Encode(data))
		assert.Error(err)
	}
}
