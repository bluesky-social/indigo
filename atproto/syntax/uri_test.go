package syntax

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
)

var uriRegex = regexp.MustCompile(`^[a-z][a-z.-]{0,80}:[[:graph:]]+$`)

func TestInteropURIsValid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/uri_syntax_valid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseURI(line)
		if err != nil {
			fmt.Println("GOOD: " + line)
		}
		assert.NoError(err)
	}
	assert.NoError(scanner.Err())
}

func TestInteropURIsInvalid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/uri_syntax_invalid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseURI(line)
		if err == nil {
			fmt.Println("BAD: " + line)
		}
		assert.Error(err)
	}
	assert.NoError(scanner.Err())
}

func BenchmarkParseURI(b *testing.B) {
	val := "https://atbin.dev"

	b.ReportAllocs()
	for range b.N {
		_, err := ParseURI(val)
		if err != nil {
			b.Fail()
		}
	}
}

func FuzzParseURI(f *testing.F) {

	f.Add("https://atbin.dev")
	f.Add("at://did:plc:kkwbptoqrj4yu7hgoey6onam/dev.atbin.record/3n47udu5e2r22")
	f.Add("did:plc:kkwbptoqrj4yu7hgoey6onam")

	f.Fuzz(func(t *testing.T, s string) {
		_, _ = ParseURI(s)
	})
}
