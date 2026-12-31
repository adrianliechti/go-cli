package termtext

import (
	"math"
	"strings"
)

// TextStart marks where the text of a line starts, after an indent, a bullet
// or a line number that Unwrap has to leave out. Terminals show nothing: it
// asks for the font they already use.
const TextStart = "\x1b[10m"

const (
	afterWord  = "\x1b[10;10m"
	afterSpace = "\x1b[10;10;10m"
)

// WrapMarked is like Wrap, and marks the lines that continue the one before
// for Unwrap. Decoration can be added in front of any line.
func WrapMarked(text string, columns int) []string { return wrap(text, columns, true) }

// Unwrap returns the plain text of lines on the screen for the clipboard. It
// joins what WrapMarked broke apart and leaves out everything before the last
// mark of a line. The text starts at column from of the first line and ends
// before column to of the last one.
func Unwrap(lines []string, from, to int) string {
	var out strings.Builder
	for i, line := range lines {
		start, mark := textStart(line)
		if i > 0 {
			switch mark {
			case afterWord:
			case afterSpace:
				out.WriteByte(' ')
			default:
				out.WriteByte('\n')
			}
		}
		if i == 0 {
			start = max(start, from)
		}
		end := math.MaxInt
		if i == len(lines)-1 {
			end = to
		}
		out.WriteString(strings.TrimRight(Strip(Slice(line, start, end)), " "))
	}
	return out.String()
}

func textStart(line string) (column int, mark string) {
	end := 0
	for _, m := range []string{TextStart, afterWord, afterSpace} {
		if i := strings.LastIndex(line, m); i >= 0 && i+len(m) > end {
			end, mark = i+len(m), m
		}
	}
	return Width(line[:end]), mark
}
