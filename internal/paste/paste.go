// Package paste reads what a terminal sends between the marks of a bracketed
// paste.
package paste

import (
	"strings"
	"unicode"

	"github.com/adrianliechti/go-cli/termtext"
)

// End is the mark after the text.
const End = "\x1b[201~"

// Text returns the pasted text with "\n" as its only line break, and without
// escape sequences and other control characters except tabs.
func Text(raw string) string {
	lines := strings.Split(breaks.Replace(raw), "\n")
	for i, line := range lines {
		// Line by line, since a sequence that never ends takes the rest along.
		lines[i] = strings.Map(printable, termtext.Strip(line))
	}
	return strings.Join(lines, "\n")
}

var breaks = strings.NewReplacer("\r\n", "\n", "\r", "\n")

func printable(ch rune) rune {
	if ch != '\t' && unicode.IsControl(ch) {
		return -1
	}
	return ch
}
