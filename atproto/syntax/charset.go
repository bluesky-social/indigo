package syntax

import ()

const (
	asciiLower = "abcdefghijklmnopqrstuvwxyz"
	asciiUpper = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	asciiDigit = "1234567890"
)

type charset [256]bool

func newCharset(sets ...string) charset {
	var cs charset
	for _, str := range sets {
		for _, c := range str {
			cs[c] = true
		}
	}
	return cs
}

func (cs *charset) matches(str string) bool {
	for _, c := range str {
		if c >= 256 || !cs[c] {
			return false
		}
	}
	return true
}
