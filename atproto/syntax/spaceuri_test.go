package syntax

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
)

var spaceuriRegex = regexp.MustCompile(`^at:space\/(?P<authority>[a-zA-Z0-9._:%-]+)\/(?P<stype>[a-zA-Z0-9.-]+)\/(?P<skey>[a-zA-Z0-9_~.:-]{1,512})(\/(?P<repo>[a-zA-Z0-9._:%-]+)(\/(?P<collection>[a-zA-Z0-9-.]+)(\/(?P<rkey>[a-zA-Z0-9_~.:-]{1,512}))?)?)?$`)

func TestSpaceURIBasic(t *testing.T) {
	assert := assert.New(t)

	_, err := ParseSpaceURI("at:space/did:plc:asdf123/com.example.space/skey")
	assert.NoError(err)

	_, err = ParseSpaceURI("at://did:plc:asdf123/space/com.example.space/skey")
	assert.Error(err)
}

func TestInteropSpaceURIsValid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/spaceuri_syntax_valid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseSpaceURI(line)
		if err != nil {
			fmt.Println("FAILED, GOOD: " + line)
		}
		assert.NoError(err)
	}
	assert.NoError(scanner.Err())
}

func TestInteropSpaceURIsInvalid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/spaceuri_syntax_invalid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseSpaceURI(line)
		if err == nil {
			fmt.Println("FAILED, BAD: " + line)
		}
		assert.Error(err)

		// invalid space URIs are also invalid space refs
		_, err = ParseSpaceRef(line)
		if err == nil {
			fmt.Println("FAILED, BAD: " + line)
		}
		assert.Error(err)
	}
	assert.NoError(scanner.Err())
}

func TestSpaceURIParts(t *testing.T) {
	assert := assert.New(t)

	testVec := [][]string{
		{"at:space/did:abc:123/io.nsid.someType/space-key", "did:abc:123", "io.nsid.someType", "space-key", "", "", "", "at:space/did:abc:123/io.nsid.someType/space-key"},
		{"at:space/did:abc:123/io.nsid.someType/space-key/did:abc:456/io.nsid.someRecord/record-key", "did:abc:123", "io.nsid.someType", "space-key", "did:abc:456", "io.nsid.someRecord", "record-key", "at:space/did:abc:123/io.nsid.someType/space-key"},
	}

	for _, parts := range testVec {
		uri, err := ParseSpaceURI(parts[0])
		assert.NoError(err)
		auth := uri.SpaceAuthority()
		assert.Equal(parts[1], auth.String())
		stype := uri.SpaceType()
		assert.Equal(parts[2], stype.String())
		skey := uri.SpaceKey()
		assert.Equal(parts[3], skey.String())
		repo := uri.Repo()
		assert.Equal(parts[4], repo.String())
		col := uri.Collection()
		assert.Equal(parts[5], col.String())
		rkey := uri.RecordKey()
		assert.Equal(parts[6], rkey.String())
		sref := uri.SpaceRef()
		assert.Equal(parts[7], sref.String())
	}
}

func TestSpaceURINoPanic(t *testing.T) {
	for _, s := range []string{"", ".", "at:space/", "at:space//", "at:space/e.com", "at:space/e.com/", "at:space/e.com//"} {
		bad := SpaceURI(s)
		_ = bad.SpaceAuthority()
		_ = bad.SpaceType()
		_ = bad.SpaceKey()
		_ = bad.SpaceRef()
		_ = bad.Repo()
		_ = bad.Collection()
		_ = bad.RecordKey()
		_ = bad.String()
	}
}

func BenchmarkParseSpaceURI(b *testing.B) {
	val := "at:space/did:plc:735r43lcgemuv2woqpvx3lso/dev.atbin.space/one/did:plc:735r43lcgemuv2woqpvx3lso/dev.atbin.record/valid"

	b.ReportAllocs()
	for range b.N {
		_, err := ParseSpaceURI(val)
		if err != nil {
			b.Fail()
		}
	}
}

func FuzzParseSpaceURI(f *testing.F) {

	f.Add("at:space/did:plc:735r43lcgemuv2woqpvx3lso/dev.atbin.space/one")
	f.Add("at:space/did:plc:735r43lcgemuv2woqpvx3lso/dev.atbin.space/one/did:plc:735r43lcgemuv2woqpvx3lso/dev.atbin.record/valid")

	f.Fuzz(func(t *testing.T, s string) {
		out, _ := ParseSpaceURI(s)
		_ = out.SpaceAuthority()
		_ = out.SpaceType()
		_ = out.SpaceKey()
		_ = out.SpaceRef()
		_ = out.Repo()
		_ = out.Collection()
		_ = out.RecordKey()
	})
}
