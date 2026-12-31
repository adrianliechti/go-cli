package termtext

import (
	"strings"
	"testing"
)

func TestSlice(t *testing.T) {
	const link = "\x1b]8;;https://example.com\x1b\\"
	for _, tc := range []struct {
		name, text string
		from, to   int
		want       string
	}{
		{"range", "abcdef", 1, 4, "bcd"},
		{"empty", "abc", 2, 2, ""},
		{"past the end", "abc", 5, 10, ""},
		{"style", "\x1b[31mred\x1b[0m text", 1, 5, "\x1b[31med\x1b[0m t"},
		{"style after the range", "ab\x1b[31mc", 0, 2, "ab"},
		{"link", link + "link" + closeLink + "!", 1, 3, link + "in" + closeLink},
		{"combining mark", "ae\u0301bc", 1, 3, "e\u0301b"},
		{"wide character that starts inside", "a界bc", 0, 2, "a界"},
		{"wide character that starts before", "a界bc", 2, 4, "b"},
		{"emoji", "a👩‍💻bc", 1, 3, "👩‍💻"},
		{"long rest", "prefix" + strings.Repeat("x", 3_600_000), 0, 6, "prefix"},
	} {
		if got := Slice(tc.text, tc.from, tc.to); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestHighlight(t *testing.T) {
	const reverse = "\x1b[7m"
	for _, tc := range []struct {
		text     string
		from, to int
		want     string
	}{
		{"abc", 1, 2, "a" + reverse + "b\x1b[0mc"},
		{"abc", 2, 5, "ab" + reverse + "c  \x1b[0m"},
		{"abc", 4, 5, "abc"},
		{"a\x1b[31mbc\x1b[0md", 0, 4, reverse + "a\x1b[31m" + reverse + "bc\x1b[0m" + reverse + "d\x1b[0m"},
	} {
		if got := Highlight(tc.text, tc.from, tc.to, reverse); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestPad(t *testing.T) {
	for text, want := range map[string]string{"ab": "ab  ", "abcde": "abc…", "界界界": "界… ", "": "    "} {
		if got := Pad(text, 4); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}
