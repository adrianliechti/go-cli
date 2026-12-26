package termtext

import (
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

func TestWrap(t *testing.T) {
	const red, bold, reset = "\x1b[31m", "\x1b[1m", "\x1b[0m"
	for _, tc := range []struct {
		in   string
		cols int
		want []string
	}{
		{"", 1, []string{""}},
		{"word\nword", 0, []string{"word\nword"}},
		{"line\r\n\nend\n", 8, []string{"line", "", "end", ""}},
		{"  one  two   three  ", 10, []string{"  one  two", "three"}},
		{"abc     def", 3, []string{"abc", "def"}},
		{"a\n    \nb", 3, []string{"a", "", "b"}},
		{"          文", 3, []string{"文"}},
		{"  indented", 4, []string{"  in", "dent", "ed"}},
		{"hello　world", 6, []string{"hello", "world"}},
		{"a b\u00a0c", 4, []string{"a", "b\u00a0c"}},
		{"a 👨‍👨‍👧‍👧中文 x", 2, []string{"a", "👨‍👨‍👧‍👧", "中", "文", "x"}},
		{"a🇨🇭b", 1, []string{"a", "🇨🇭", "b"}},
		{"e\u0301x", 1, []string{"e\u0301", "x"}},
		{red + "ab c\nd", 2, []string{red + "ab" + reset, red + "c" + reset, red + "d" + reset}},
		{red + "ab " + reset + "cd", 2, []string{red + "ab" + reset, "cd"}},
		{red + "a" + bold + "b c", 2, []string{red + "a" + bold + "b" + reset, red + bold + "c" + reset}},
		{"e" + red + "\u0301x", 1, []string{"e" + red + "\u0301" + reset, red + "x" + reset}},
		{red + "a\n" + reset + "\nb", 1, []string{red + "a" + reset, "", "b"}},
		{"x\x1b[2J\x1b]52;c;secret\ay\x1b[", 2, []string{"xy"}},
	} {
		if got := Wrap(tc.in, tc.cols); !slices.Equal(got, tc.want) {
			t.Errorf("Wrap(%q, %d) = %q, want %q", tc.in, tc.cols, got, tc.want)
		}
	}
}

func TestWrapHyperlinks(t *testing.T) {
	const open = "\x1b]8;;file:///tmp/one%20two#L42\x1b\\"
	const close = "\x1b]8;;\x1b\\"
	s := "\x1b]8;id=7;file:///tmp/one%20two#L42\aabc\ndef\x1b]8;;\ag"
	want := []string{open + "ab" + close, open + "c" + close, open + "de" + close, open + "f" + close + "g"}
	if got := Wrap(s, 2); !slices.Equal(got, want) {
		t.Errorf("Wrap = %q, want %q", got, want)
	}

	for _, target := range []string{"file:local", "javascript:foo", "https://", "http://example.org/\n", strings.Repeat("a", 8200)} {
		linked := "\x1b]8;;" + target + "\ahello" + close
		if got := Wrap(linked, 5); !slices.Equal(got, []string{"hello"}) {
			t.Errorf("invalid hyperlink survived wrapping: %.80q", got)
		}
	}
}

func FuzzWrap(f *testing.F) {
	for _, s := range []string{"", "\n\n", "   x ", "🌼🇨🇭é", "👩\x1b[32m🏽‍💻 text", "\x1b]8;;https://a.org\aab", "\x1b[31mred\ntext\x1b[m"} {
		f.Add(s, uint8(1))
	}
	f.Fuzz(func(t *testing.T, s string, n uint8) {
		if !utf8.ValidString(s) {
			t.Skip()
		}
		cols := int(n) + 1
		rows := Wrap(s, cols)
		var text strings.Builder
		for _, row := range rows {
			if !utf8.ValidString(row) || Width(row) > max(2, cols) || strings.Contains(row, "\n") {
				t.Fatalf("Wrap(%q, %d) produced invalid row %q", s, cols, row)
			}
			text.WriteString(Strip(row))
		}
		if strings.Join(strings.FieldsFunc(text.String(), unicode.IsSpace), "") != strings.Join(strings.FieldsFunc(Strip(s), unicode.IsSpace), "") {
			t.Fatalf("Wrap(%q, %d) lost or changed text: %q", s, cols, rows)
		}
	})
}
