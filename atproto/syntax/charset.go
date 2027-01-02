package syntax

const (
	asciiLower = "abcdefghijklmnopqrstuvwxyz"
	asciiUpper = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	asciiDigit = "0123456789"
)

type charset [256]bool

func newCharset(sets ...string) charset {
	var cs charset
	for _, str := range sets {
		for i := 0; i < len(str); i++ {
			cs[str[i]] = true
		}
	}
	return cs
}

func (cs *charset) matches(str string) bool {
	for i := 0; i < len(str); i++ {
		if !cs[str[i]] {
			return false
		}
	}
	return true
}
