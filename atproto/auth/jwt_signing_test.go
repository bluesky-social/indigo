package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Importing this package must not break ES256 for other users of golang-jwt in the same process
func TestStandardES256Keys(t *testing.T) {
	assert := assert.New(t)
	require := require.New(t)

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(err)
	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(err)

	signed, err := jwt.NewWithClaims(jwt.GetSigningMethod("ES256"), jwt.RegisteredClaims{Issuer: "someone"}).SignedString(key)
	require.NoError(err)

	_, err = jwt.Parse(signed, func(*jwt.Token) (any, error) { return &key.PublicKey, nil })
	assert.NoError(err)

	_, err = jwt.Parse(signed, func(*jwt.Token) (any, error) { return &other.PublicKey, nil })
	assert.ErrorIs(err, jwt.ErrTokenSignatureInvalid)

	// not a key at all
	_, err = jwt.Parse(signed, func(*jwt.Token) (any, error) { return []byte("secret"), nil })
	assert.ErrorIs(err, jwt.ErrInvalidKeyType)

	// ES256K is not a standard golang-jwt method, so it still only takes atcrypto keys
	_, err = jwt.NewWithClaims(jwt.GetSigningMethod("ES256K"), jwt.RegisteredClaims{}).SignedString(key)
	assert.ErrorIs(err, jwt.ErrInvalidKeyType)
}
