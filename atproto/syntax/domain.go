package syntax

import ()

var digitChars = newCharset(asciiDigit)
var dnsPartChars = newCharset(asciiLower, asciiUpper, asciiDigit, "-")

func isValidDomainPart(raw string) bool {
	if raw == "" || len(raw) > 63 {
		return false
	}
	if raw[0] == '-' || raw[len(raw)-1] == '-' {
		return false
	}
	if !dnsPartChars.matches(raw) {
		return false
	}
	return true
}

func isValidDomainTLD(raw string) bool {
	if !isValidDomainPart(raw) {
		return false
	}
	if digitChars.matches(raw[0:1]) {
		return false
	}
	return true
}
