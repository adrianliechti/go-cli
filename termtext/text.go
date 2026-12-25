// Package termtext measures terminal text in display cells and edits plain
// text at Unicode grapheme boundaries. Ambiguous widths count as one cell.
package termtext

import (
	"iter"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/width"
)

// Next returns the byte length and cell width of the first extended grapheme
// cluster in plain text. Both are zero for an empty string.
func Next(s string) (size, cells int) {
	n := clusterLen(s)
	if n == 1 && s[0] >= ' ' && s[0] < 0x7f {
		return 1, 1
	}
	return n, clusterWidth(s[:n])
}

// Graphemes yields each cluster of plain text and its width in terminal cells.
func Graphemes(s string) iter.Seq2[string, int] {
	return func(yield func(string, int) bool) {
		for text := s; text != ""; {
			n, cells := Next(text)
			if !yield(text[:n], cells) {
				return
			}
			text = text[n:]
		}
	}
}

func clusterWidth(s string) int {
	for s != "" {
		r, n := utf8.DecodeRuneInString(s)
		prop := property(r)
		s = s[n:]
		switch prop & classMask {
		case prepend:
			continue // the base follows
		case cr, lf, control, extend, zwj:
			return 0
		case regional:
			if other, _ := utf8.DecodeRuneInString(s); property(other)&classMask == regional {
				return 2 // a pair of regional indicators forms a flag
			}
			return 1
		}
		// Treat keycaps, joined emoji and emoji with a skin tone as one glyph.
		if r == '#' || r == '*' || r >= '0' && r <= '9' {
			if strings.ContainsRune(s, '\u20e3') {
				return 2
			}
		}
		if prop&pictographic != 0 {
			next, _ := utf8.DecodeRuneInString(s)
			switch {
			case next == '\ufe0e':
				return 1 // text presentation
			case next == '\ufe0f', next >= 0x1f3fb && next <= 0x1f3ff, strings.ContainsRune(s, '\u200d'):
				return 2
			}
		}
		if prop&emojiPresentation != 0 {
			return 2
		}
		switch width.LookupRune(r).Kind() {
		case width.EastAsianWide, width.EastAsianFullwidth:
			return 2
		}
		return 1
	}
	return 0
}

// Width measures one line of terminal text. ANSI escapes, control characters
// and combining marks add no cells. Tabs should be expanded by the caller.
func Width(s string) int {
	cells := 0
	for _, w := range Graphemes(Strip(s)) {
		cells += w
	}
	return cells
}

// Cut splits plain text at the last grapheme boundary that fits in columns
// cells and reports how many cells the first part occupies.
func Cut(s string, columns int) (head, tail string, cells int) {
	for tail = s; tail != ""; {
		n, w := Next(tail)
		if cells+w > columns {
			break
		}
		cells += w
		tail = tail[n:]
	}
	return s[:len(s)-len(tail)], tail, cells
}

// Truncate fits a line in columns cells. If necessary it clips whole graphemes,
// closes any active ANSI styles and hyperlinks, and appends a plain suffix.
// The suffix itself is clipped if it exceeds the available width.
func Truncate(s string, columns int, suffix string) string {
	if columns <= 0 {
		return ""
	}
	plain := Strip(s)
	if _, rest, _ := Cut(plain, columns); rest == "" {
		return s
	}
	suffix, _, used := Cut(suffix, columns)
	head, _, _ := Cut(plain, columns-used)
	if len(plain) == len(s) || len(head) == 0 {
		return head + suffix
	}
	return styledPrefix(s, len(head)) + suffix
}
