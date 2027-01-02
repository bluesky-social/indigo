package syntax

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
)

var didRegex = regexp.MustCompile(`^did:[a-z]+:[a-zA-Z0-9._:%-]*[a-zA-Z0-9._-]$`)

func TestInteropDIDsValid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/did_syntax_valid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseDID(line)
		if err != nil {
			fmt.Println("GOOD: " + line)
		}
		assert.NoError(err)
	}
	assert.NoError(scanner.Err())
}

func TestInteropDIDsInvalid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/did_syntax_invalid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseDID(line)
		if err == nil {
			fmt.Println("BAD: " + line)
		}
		assert.Error(err)
	}
	assert.NoError(scanner.Err())
}

func TestDIDParts(t *testing.T) {
	assert := assert.New(t)
	d, err := ParseDID("did:example:123456789abcDEFghi")
	assert.NoError(err)
	assert.Equal("example", d.Method())
	assert.Equal("123456789abcDEFghi", d.Identifier())
	assert.Equal(d.String(), d.AtIdentifier().String())
}

func TestDIDNoPanic(t *testing.T) {
	for _, s := range []string{"", ":", "::"} {
		bad := DID(s)
		_ = bad.Identifier()
		_ = bad.Method()
		_ = bad.AtIdentifier()
		_ = bad.AtIdentifier().String()
	}
}

func BenchmarkParseDID(b *testing.B) {
	val := "did:plc:kkwbptoqrj4yu7hgoey6onam"
	//val := "did:example:123456789abcDEFghi"

	b.ReportAllocs()
	for range b.N {
		_, err := ParseDID(val)
		if err != nil {
			b.Fail()
		}
	}
}

func FuzzParseDID(f *testing.F) {

	f.Add("did:plc:kkwbptoqrj4yu7hgoey6onam")
	f.Add("did:web:example.com")

	f.Fuzz(func(t *testing.T, s string) {
		_, _ = ParseDID(s)
	})
}
