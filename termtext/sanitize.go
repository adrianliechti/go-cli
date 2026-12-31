package termtext

import (
	"strings"
	"unicode"
)

// Sanitize makes untrusted text safe to print. It removes escape sequences,
// control characters and invisible formatting such as bidirectional overrides
// and zero-width characters, which can hide or reorder what a user reads.
// Newlines stay and tabs become two spaces.
func Sanitize(s string) string {
	if !strings.ContainsFunc(s, unsafe) {
		return s
	}
	// Remove whole sequences first. Dropping only the ESC byte would leave
	// their printable part behind.
	return strings.Map(func(r rune) rune {
		if r != '\t' && unsafe(r) {
			return -1
		}
		return r
	}, strings.ReplaceAll(Strip(s), "\t", "  "))
}

func unsafe(r rune) bool {
	return r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r))
}
