package syntax

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
)

var cidRegex = regexp.MustCompile(`^[a-zA-Z0-9+=]{8,256}$`)

func TestInteropCIDsValid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/cid_syntax_valid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseCID(line)
		if err != nil {
			fmt.Println("GOOD: " + line)
		}
		assert.NoError(err)
	}
	assert.NoError(scanner.Err())
}

func TestInteropCIDsInvalid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/cid_syntax_invalid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseCID(line)
		if err == nil {
			fmt.Println("BAD: " + line)
		}
		assert.Error(err)
	}
	assert.NoError(scanner.Err())
}

func BenchmarkParseCID(b *testing.B) {
	val := "bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi"

	b.ReportAllocs()
	for range b.N {
		_, err := ParseCID(val)
		if err != nil {
			b.Fail()
		}
	}
}

func FuzzParseCID(f *testing.F) {

	f.Add("bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi")

	f.Fuzz(func(t *testing.T, s string) {
		_, _ = ParseCID(s)
	})
}
