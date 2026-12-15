package ui

import (
	"strings"
	"unicode"
)

// Printable returns what s types into a text field: s without its control
// characters, such as the newlines of a paste.
func Printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}
