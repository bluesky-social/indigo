package syntax

import (
	"bufio"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestInteropLanguagesValid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/language_syntax_valid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseLanguage(line)
		if err != nil {
			fmt.Println("GOOD: " + line)
		}
		assert.NoError(err)
	}
	assert.NoError(scanner.Err())
}

func TestInteropLanguagesInvalid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/language_syntax_invalid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseLanguage(line)
		if err == nil {
			fmt.Println("BAD: " + line)
		}
		assert.Error(err)
	}
	assert.NoError(scanner.Err())
}

func TestLanguagePrivateUse(t *testing.T) {
	assert := assert.New(t)
	for _, s := range []string{"x-fr-CH", "X-fr-CH", "x-a"} {
		_, err := ParseLanguage(s)
		assert.NoError(err, s)
	}
	for _, s := range []string{"x", "X", "x-", "x--a"} {
		_, err := ParseLanguage(s)
		assert.Error(err, s)
	}
}
