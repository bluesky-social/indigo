package syntax

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAnyATURIBasic(t *testing.T) {
	assert := assert.New(t)

	validGlobal := []string{
		"at://did:abc:123/io.NsId.someFunc/record-KEY",
	}
	validSpace := []string{
		"at:space/did:abc:123/io.nsid.someType/space-key",
	}
	invalid := []string{
		"https://example.com",
		"at://blah",
		"at:blah",
	}

	for _, s := range validGlobal {
		_, err := ParseAnyATURI(s)
		assert.NoError(err, s)
	}
	for _, s := range validSpace {
		_, err := ParseAnyATURI(s)
		assert.NoError(err, s)
	}
	for _, s := range invalid {
		_, err := ParseAnyATURI(s)
		assert.Error(err, s)
	}
}
