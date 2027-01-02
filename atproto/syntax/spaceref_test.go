package syntax

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
)

var spacerefRegex = regexp.MustCompile(`^at:space\/(?P<authority>[a-zA-Z0-9._:%-]+)\/(?P<stype>[a-zA-Z0-9.-]+)\/(?P<skey>[a-zA-Z0-9_~.:-]{1,512})$`)

func TestSpaceRefBasic(t *testing.T) {
	assert := assert.New(t)

	_, err := ParseSpaceRef("at:space/did:plc:asdf123/com.example.space/skey")
	assert.NoError(err)

	_, err = ParseSpaceRef("at://did:plc:asdf123/space/com.example.space/skey")
	assert.Error(err)

	ref := NewSpaceRef(DID("did:plc:asdf123"), NSID("com.example.space"), RecordKey("skey"))
	_, err = ParseSpaceRef(ref.String())
	assert.NoError(err)
}

func TestInteropSpaceRefsValid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/spaceref_syntax_valid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseSpaceRef(line)
		if err != nil {
			fmt.Println("FAILED, GOOD: " + line)
		}
		assert.NoError(err)

		// valid SpaceRef are also valid SpaceURI
		_, err = ParseSpaceURI(line)
		if err != nil {
			fmt.Println("FAILED, GOOD: " + line)
		}
		assert.NoError(err)
	}
	assert.NoError(scanner.Err())
}

func TestInteropSpaceRefsInvalid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/spaceref_syntax_invalid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseSpaceRef(line)
		if err == nil {
			fmt.Println("FAILED, BAD: " + line)
		}
		assert.Error(err)
	}
	assert.NoError(scanner.Err())
}

func TestSpaceRefParts(t *testing.T) {
	assert := assert.New(t)

	testVec := [][]string{
		{"at:space/did:abc:123/io.nsid.someType/space-key", "did:abc:123", "io.nsid.someType", "space-key"},
	}

	for _, parts := range testVec {
		uri, err := ParseSpaceRef(parts[0])
		assert.NoError(err)
		auth := uri.SpaceAuthority()
		assert.Equal(parts[1], auth.String())
		stype := uri.SpaceType()
		assert.Equal(parts[2], stype.String())
		skey := uri.SpaceKey()
		assert.Equal(parts[3], skey.String())
	}
}

func TestSpaceRefNoPanic(t *testing.T) {
	for _, s := range []string{"", ".", "at:space/", "at:space//", "at:space/e.com", "at:space/e.com/", "at:space/e.com//"} {
		bad := SpaceRef(s)
		_ = bad.SpaceAuthority()
		_ = bad.SpaceType()
		_ = bad.SpaceKey()
		_ = bad.String()
	}
}

func BenchmarkParseSpaceRef(b *testing.B) {
	val := "at:space/did:plc:735r43lcgemuv2woqpvx3lso/dev.atbin.space/one"

	b.ReportAllocs()
	for range b.N {
		_, err := ParseSpaceRef(val)
		if err != nil {
			b.Fail()
		}
	}
}

func FuzzParseSpaceRef(f *testing.F) {

	f.Add("at:space/did:plc:735r43lcgemuv2woqpvx3lso/dev.atbin.space/one")

	f.Fuzz(func(t *testing.T, s string) {
		out, _ := ParseSpaceRef(s)
		_ = out.SpaceAuthority()
		_ = out.SpaceType()
		_ = out.SpaceKey()
	})
}
