package termtext

import (
	"slices"
	"strings"
	"testing"
)

func TestUnwrap(t *testing.T) {
	const text = "\x1b[1mThe quick\x1b[0m brown fox\njumps over\n\nhttps://example.com/long/path 世界世界世界"
	for width := 2; width < 50; width++ {
		lines := WrapMarked(text, width)
		plain := Wrap(text, width)
		for i, line := range lines {
			if Strip(line) != Strip(plain[i]) || Width(line) != Width(plain[i]) {
				t.Fatalf("width %d: line %q, Wrap has %q", width, line, plain[i])
			}
			lines[i] = "\x1b[2m 1│ " + TextStart + line
		}
		if got, want := Unwrap(lines, 0, 1000), Strip(text); got != want {
			t.Fatalf("width %d: %q, want %q", width, got, want)
		}
	}
}

func TestUnwrapPart(t *testing.T) {
	lines := WrapMarked("one two three", 7) // one two, three
	for i := range lines {
		lines[i] = "› " + lines[i] + "  "
	}
	lines[0] = "● " + TextStart + strings.TrimPrefix(lines[0], "› ")
	for _, test := range []struct {
		lines    []string
		from, to int
		want     string
	}{
		{lines, 0, 100, "one two three"},
		{lines, 6, 4, "two th"},
		{lines, 6, 1, "two "}, // ends in the decoration
		{lines[1:], 0, 100, "three"},
		{lines[1:], 4, 6, "re"},
		{lines[:1], 3, 5, "ne"},
		{[]string{"a", "", "  b  "}, 0, 100, "a\n\n  b"},
		{nil, 0, 0, ""},
	} {
		if got := Unwrap(slices.Clone(test.lines), test.from, test.to); got != test.want {
			t.Errorf("Unwrap(%q, %d, %d) = %q, want %q", test.lines, test.from, test.to, got, test.want)
		}
	}
}
