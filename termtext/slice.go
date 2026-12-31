package termtext

import (
	"math"
	"strings"
)

// Slice returns the characters that start in the columns [from, to) of a
// styled line, with their styles and hyperlinks.
func Slice(s string, from, to int) string {
	c := wrapCursor{raw: s}
	var out *strings.Builder
	for column := 0; c.raw != "" && column < to; {
		if c.raw[0] == '\x1b' {
			n := escapeLen(c.raw)
			c.escape(c.raw[:n], out)
			c.raw = c.raw[n:]
			continue
		}
		n, cells := Next(c.raw)
		if column >= from {
			if out == nil {
				out = new(strings.Builder)
				out.Write(c.sgr)
				out.WriteString(c.link)
			}
			out.WriteString(c.raw[:n])
		}
		column += cells
		c.raw = c.raw[n:]
	}
	if out == nil {
		return ""
	}
	c.close(out)
	return out.String()
}

// Highlight adds a style, given as an SGR sequence, to the columns
// [from, to) of a styled line. It extends a line that ends in between.
func Highlight(s string, from, to int, style string) string {
	width := Width(s)
	if from >= to || from > width {
		return s
	}
	var out strings.Builder
	out.WriteString(Slice(s, 0, from))
	out.WriteString(style)
	for middle := Slice(s, from, to); middle != ""; {
		n := strings.IndexByte(middle, '\x1b')
		if n < 0 {
			out.WriteString(middle)
			break
		}
		end := n + escapeLen(middle[n:])
		out.WriteString(middle[:end])
		if middle[end-1] == 'm' {
			out.WriteString(style)
		}
		middle = middle[end:]
	}
	out.WriteString(strings.Repeat(" ", max(0, to-max(width, from))))
	out.WriteString("\x1b[0m")
	out.WriteString(Slice(s, to, math.MaxInt))
	return out.String()
}

// Pad extends or truncates a styled line to exactly the given columns.
func Pad(s string, columns int) string {
	width := Width(s)
	if width > columns {
		s = Truncate(s, columns, "…")
		width = Width(s) // a wide character can leave a cell free
	}
	return s + strings.Repeat(" ", max(0, columns-width))
}
