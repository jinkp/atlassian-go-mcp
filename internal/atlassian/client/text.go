package client

import (
	"strings"
	"unicode/utf8"
)

const maxErrorText = 400

// ErrorText is a text of the API ready for an error message: one line, not long.
func ErrorText(s string) string {
	s = strings.Join(strings.Fields(strings.ToValidUTF8(s, "")), " ")
	if len(s) <= maxErrorText {
		return s
	}
	n := maxErrorText
	for !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "..."
}
