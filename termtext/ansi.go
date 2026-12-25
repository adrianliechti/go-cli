package termtext

import "strings"

// Strip removes ANSI escape sequences, including CSI styling and OSC links.
// Printable text, tabs and newlines are preserved.
func Strip(s string) string {
	if !strings.Contains(s, "\x1b") {
		return s
	}
	var out strings.Builder
	for {
		i := strings.IndexByte(s, '\x1b')
		if i < 0 {
			out.WriteString(s)
			return out.String()
		}
		out.WriteString(s[:i])
		s = s[i+escapeLen(s[i:]):]
	}
}

// escapeLen consumes one escape sequence starting with ESC. An incomplete
// sequence at the end of a line occupies no cells.
func escapeLen(s string) int {
	if len(s) < 2 {
		return len(s)
	}
	switch s[1] {
	case '[':
		for i := 2; i < len(s); i++ {
			if s[i] >= 0x40 && s[i] <= 0x7e {
				return i + 1
			}
		}
	case ']', 'P', '_', '^', 'X':
		for i := 2; i < len(s); i++ {
			if s[i] == '\a' && s[1] == ']' {
				return i + 1
			}
			if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '\\' {
				return i + 2
			}
		}
	default:
		for i := 1; i < len(s); i++ {
			if s[i] < 0x20 || s[i] > 0x7e {
				return i // a control or UTF-8 rune begins a new character
			}
			if s[i] > 0x2f {
				return i + 1
			}
		}
	}
	return len(s)
}

// The byte budget comes from the stripped string, so even a style change
// between a base character and a combining mark preserves the whole cluster.
func styledPrefix(s string, visible int) string {
	rest := s
	var style, link bool
	for visible > 0 {
		i := strings.IndexByte(rest, '\x1b')
		if i < 0 || i >= visible {
			rest = rest[visible:]
			break
		}
		visible -= i
		rest = rest[i:]
		n := escapeLen(rest)
		esc := rest[:n]
		rest = rest[n:]
		switch {
		case strings.HasPrefix(esc, "\x1b[") && strings.HasSuffix(esc, "m"):
			style = esc != "\x1b[0m" && esc != "\x1b[m"
		case strings.HasPrefix(esc, "\x1b]8;"):
			body := strings.TrimSuffix(strings.TrimSuffix(esc[4:], "\x1b\\"), "\a")
			_, url, _ := strings.Cut(body, ";")
			link = url != ""
		}
	}
	head := s[:len(s)-len(rest)]
	if link {
		head += "\x1b]8;;\x1b\\"
	}
	if style {
		head += "\x1b[0m"
	}
	return head
}
