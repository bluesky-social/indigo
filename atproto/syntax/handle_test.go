package syntax

import (
	"bufio"
	"encoding"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
)

var handleRegex = regexp.MustCompile(`^([a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func TestInteropHandlesValid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/handle_syntax_valid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseHandle(line)
		if err != nil {
			fmt.Println("FAILED, GOOD: " + line)
		}
		assert.NoError(err)
	}
	assert.NoError(scanner.Err())
}

func TestInteropHandlesInvalid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/handle_syntax_invalid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseHandle(line)
		if err == nil {
			fmt.Println("FAILED, BAD: " + line)
		}
		assert.Error(err)
	}
	assert.NoError(scanner.Err())
}

func TestHandleNormalize(t *testing.T) {
	assert := assert.New(t)

	handle, err := ParseHandle("JoHn.TeST")
	assert.NoError(err)
	assert.Equal("john.test", string(handle.Normalize()))
	assert.NoError(err)
	assert.Equal(handle.String(), handle.AtIdentifier().String())

	_, err = ParseHandle("JoH!n.TeST")
	assert.Error(err)
}

func TestHandleMore(t *testing.T) {
	assert := assert.New(t)

	assert.Equal("dev", Handle("HANDLE.ATBIN.DEV").TLD())
	assert.True(Handle("HANDLE.ATBIN.DEV").AllowedTLD())
	assert.False(Handle("handle.local").AllowedTLD())
	assert.False(Handle("HANDLE.LOCAL").AllowedTLD())
	assert.False(Handle("handle.invalid").AllowedTLD())
	assert.False(Handle("HANDLE.INVALID").AllowedTLD())
	assert.True(Handle("handle.invalid").IsInvalidHandle())
	assert.True(Handle("HANDLE.INVALID").IsInvalidHandle())
}

func TestHandleNoPanic(t *testing.T) {
	for _, s := range []string{"", ".", ".."} {
		bad := Handle(s)
		_ = bad.Normalize()
		_ = bad.TLD()
		_ = bad.AllowedTLD()
		_ = bad.AtIdentifier()
		_ = bad.AtIdentifier().String()
	}
}
func TestHandleInterfaces(t *testing.T) {
	h := Handle("e.com")
	var _ encoding.TextMarshaler = h
	var _ encoding.TextUnmarshaler = &h
}

func BenchmarkParseHandle(b *testing.B) {
	val := "handle.atbin.dev"

	b.ReportAllocs()
	for range b.N {
		_, err := ParseHandle(val)
		if err != nil {
			b.Fail()
		}
	}
}

func FuzzParseHandle(f *testing.F) {

	f.Add("handle.atbin.dev")

	f.Fuzz(func(t *testing.T, s string) {
		_, _ = ParseHandle(s)
	})
}
