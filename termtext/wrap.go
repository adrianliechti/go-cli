package termtext

import (
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Wrap breaks text at spaces or, for long words, between grapheme clusters.
// It preserves explicit line breaks and indentation, drops spaces at a
// break, and keeps a cluster wider than columns on a line of its own.
// As with Width, expand tabs first.
//
// Each line closes and reopens SGR styles and supported OSC 8 hyperlinks
// as needed. Other escape sequences are omitted. For nonpositive columns
// Wrap returns the input unchanged as a single element.
func Wrap(text string, columns int) []string { return wrap(text, columns, false) }

func wrap(text string, columns int, marked bool) []string {
	if columns <= 0 {
		return []string{text}
	}
	// Measure the stripped text so an escape between two code points in
	// one grapheme never creates a false break. Replay escapes only once.
	plain := Strip(text)
	cursor := wrapCursor{raw: text}
	var lines []string
	offset := 0
	for raw := range strings.SplitSeq(plain, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		mark := ""
		for start := 0; ; {
			end, next := wrapCut(line[start:], columns)
			if end > 0 || start+next == len(line) {
				part := line[start : start+end]
				if len(plain) != len(text) && end > 0 {
					part = cursor.render(offset+start, offset+start+end)
				}
				lines = append(lines, mark+part)
			}
			if marked {
				mark = afterWord
				if next > end {
					mark = afterSpace
				}
			}
			start += next
			if start == len(line) {
				break
			}
		}
		offset += len(raw) + 1
	}
	return lines
}

// wrapCut returns the end of one row and the beginning of the next, both
// byte offsets. Remember a whole run of spaces as one possible break.
func wrapCut(s string, columns int) (end, next int) {
	cells, gap, after := 0, -1, -1
	for i := 0; i < len(s); {
		n, w := Next(s[i:])
		if breakSpace(s[i : i+n]) {
			if after != i {
				gap = i
			}
			after = i + n
		} else if cells > 0 && cells+w > columns {
			// Preserve leading indentation if at least one glyph fits.
			if gap > 0 || gap == 0 && after == i {
				return gap, after
			}
			return i, i
		}
		cells += w
		i += n
	}
	if after == len(s) {
		return gap, after
	}
	return len(s), len(s)
}

func breakSpace(cluster string) bool {
	if len(cluster) == 1 {
		return cluster == " " || cluster == "\t"
	}
	r, n := utf8.DecodeRuneInString(cluster)
	return n == len(cluster) && r != '\u00a0' && r != '\u202f' && unicode.IsSpace(r)
}

const closeLink = "\x1b]8;;\x1b\\"

// ValidHyperlink reports whether an OSC 8 destination points to an HTTP(S)
// host or an absolute file path without embedded control characters.
func ValidHyperlink(destination string) bool {
	if len(destination) > 8192 || !utf8.ValidString(destination) || strings.ContainsFunc(destination, unicode.IsControl) {
		return false
	}
	u, err := url.Parse(destination)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "http", "https":
		return u.Host != ""
	case "file":
		return strings.HasPrefix(u.Path, "/")
	}
	return false
}

type wrapCursor struct {
	raw  string // remaining input
	pos  int    // byte offset in the stripped text
	sgr  []byte
	link string
}

func (c *wrapCursor) render(start, end int) string {
	c.advance(start, nil)
	var b strings.Builder
	b.Write(c.sgr)
	b.WriteString(c.link)
	c.advance(end, &b)
	c.close(&b)
	return b.String()
}

func (c *wrapCursor) close(b *strings.Builder) {
	if c.link != "" {
		b.WriteString(closeLink)
	}
	if len(c.sgr) > 0 {
		b.WriteString("\x1b[0m")
	}
}

// advance skips discarded whitespace or copies a visible span. With a nil
// writer, also apply escapes immediately before the span's first character.
func (c *wrapCursor) advance(to int, dst *strings.Builder) {
	for c.pos < to || dst == nil && strings.HasPrefix(c.raw, "\x1b") {
		if c.raw[0] == '\x1b' {
			n := escapeLen(c.raw)
			c.escape(c.raw[:n], dst)
			c.raw = c.raw[n:]
			continue
		}
		n := to - c.pos
		if i := strings.IndexByte(c.raw[:n], '\x1b'); i >= 0 {
			n = i
		}
		if dst != nil {
			dst.WriteString(c.raw[:n])
		}
		c.raw = c.raw[n:]
		c.pos += n
	}
}

func (c *wrapCursor) escape(seq string, dst *strings.Builder) {
	switch {
	case strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m"):
		// Only replay SGR parameters. Bound the history even for streams
		// that repeatedly change colors without ever sending a reset.
		const maxStyle = 1024
		if len(seq) > maxStyle {
			return
		}
		params := seq[2 : len(seq)-1]
		for _, r := range params {
			if (r < '0' || r > '9') && r != ';' && r != ':' {
				return
			}
		}
		if params == "" || params == "0" {
			c.sgr = c.sgr[:0]
		} else {
			if strings.HasPrefix(params, "0;") || len(c.sgr)+len(seq) > maxStyle {
				c.sgr = c.sgr[:0]
			}
			c.sgr = append(c.sgr, seq...)
		}
		if dst != nil {
			dst.WriteString(seq)
		}
	case strings.HasPrefix(seq, "\x1b]8;"):
		body := strings.TrimSuffix(strings.TrimSuffix(seq[4:], "\x1b\\"), "\a")
		_, target, ok := strings.Cut(body, ";")
		if !ok || target != "" && !ValidHyperlink(target) {
			return
		}
		if c.link != "" && dst != nil {
			dst.WriteString(closeLink)
		}
		c.link = ""
		if target != "" {
			c.link = "\x1b]8;;" + target + "\x1b\\"
			if dst != nil {
				dst.WriteString(c.link)
			}
		}
	}
}
