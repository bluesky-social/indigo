package syntax

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
)

var recordKeyRegex = regexp.MustCompile(`^[a-zA-Z0-9_~.:-]{1,512}$`)

func TestInteropRecordKeysValid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/recordkey_syntax_valid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseRecordKey(line)
		if err != nil {
			fmt.Println("FAILED, GOOD: " + line)
		}
		assert.NoError(err)
	}
	assert.NoError(scanner.Err())
}

func TestInteropRecordKeysInvalid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/recordkey_syntax_invalid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseRecordKey(line)
		if err == nil {
			fmt.Println("FAILED, BAD: " + line)
		}
		assert.Error(err)
	}
	assert.NoError(scanner.Err())
}

func TestRecordKeyNoPanic(t *testing.T) {
	for _, s := range []string{"", "a", ".", ".."} {
		bad := RecordKey(s)
		_ = bad.String()
	}
}

func BenchmarkParseRecordKey(b *testing.B) {
	val := "3n47t2m4k3g22"

	b.ReportAllocs()
	for range b.N {
		_, err := ParseRecordKey(val)
		if err != nil {
			b.Fail()
		}
	}
}

func FuzzParseRecordKey(f *testing.F) {

	f.Add("3n47t2m4k3g22")

	f.Fuzz(func(t *testing.T, s string) {
		_, _ = ParseRecordKey(s)
	})
}
