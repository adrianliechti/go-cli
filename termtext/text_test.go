package termtext

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestWidthAndCut(t *testing.T) {
	for s, want := range map[string]int{
		"": 0, "abc": 3, "é": 1, "e\u0301": 1, "国語": 4, "Ａ": 2, "✈": 1,
		"✈️": 2, "✈︎": 1, "🇨🇭": 2, "🇨🇭🇯🇵": 4, "👩🏽‍💻": 2, "1️⃣": 2, "🏳️‍🌈": 2,
		"a\u200bb": 2, "각": 2, "क्ष": 1, "\u0302": 0, "\x00\r\n\t": 0,
	} {
		if got := Width(s); got != want {
			t.Errorf("Width(%q) = %d, want %d", s, got, want)
		}
		for i := range want + 1 {
			head, tail, cells := Cut(s, i)
			if head+tail != s || !utf8.ValidString(head) || cells != Width(head) || cells > i || cells+Width(tail) != want {
				t.Errorf("Cut(%q, %d) = %q, %q, %d", s, i, head, tail, cells)
			}
		}
	}
	if n, w := Next(""); n != 0 || w != 0 {
		t.Errorf("Next(empty) = %d, %d", n, w)
	}
}

func TestGraphemes(t *testing.T) {
	want := []string{"e\u0301", "🇨🇭", "👩🏽‍💻", "1️⃣", "क्ष", "x"}
	s := strings.Join(want, "")
	graphemes := Graphemes(s)
	for part := range graphemes {
		if part != want[0] {
			t.Errorf("first cluster = %q", part)
		}
		break
	}
	var got []string
	for part := range graphemes {
		got = append(got, part)
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	for i := range slices.Backward(want) {
		s = TrimLast(s)
		if s != strings.Join(want[:i], "") {
			t.Errorf("trim to %d: %q", i, s)
		}
	}
	if TrimLast("") != "" {
		t.Fatal("trimmed empty string")
	}
}

func TestStyledText(t *testing.T) {
	const red, reset = "\x1b[31m", "\x1b[0m"
	const open, close = "\x1b]8;;https://example.org/a\x1b\\", "\x1b]8;;\x1b\\"
	for _, tc := range []struct {
		text string
		cols int
		want string
	}{
		{"hello", 0, ""},
		{"hello", 1, "…"},
		{"a👨‍👩‍👧‍👦bc", 3, "a…"},
		{"a👨‍👩‍👧‍👦bc", 4, "a👨‍👩‍👧‍👦…"},
		{"e" + red + "\u0301abc" + reset, 2, "e" + red + "\u0301" + reset + "…"},
		{open + "日本語" + close, 3, open + "日" + close + "…"},
		{red + open + "xyz" + close + reset, 2, red + open + "x" + close + reset + "…"},
		{red + "A" + reset + "BCD", 3, red + "A" + reset + "B…"},
		{open + "OK" + close, 2, open + "OK" + close},
	} {
		got := Truncate(tc.text, tc.cols, "…")
		if got != tc.want || Width(got) > tc.cols {
			t.Errorf("Truncate(%q, %d) = %q, want %q", tc.text, tc.cols, got, tc.want)
		}
	}
	if got := Truncate("long", 2, "..."); got != ".." {
		t.Errorf("long suffix = %q", got)
	}
	if got := Strip("a\x1b]11;blue\ab\x1b[0m\x1b["); got != "ab" {
		t.Errorf("strip = %q", got)
	}
}

func FuzzTruncate(f *testing.F) {
	for _, s := range []string{"plain", "🌼🇨🇭é", "\x1b[1mRed\x1b[0m", "\x1b]8;"} {
		f.Add(s, uint8(3))
	}
	f.Fuzz(func(t *testing.T, s string, n uint8) {
		val := Truncate(s, int(n), "…")
		if utf8.ValidString(s) && !utf8.ValidString(val) || Width(val) > int(n) {
			t.Fatalf("Truncate(%q, %d) = %q", s, n, val)
		}
		if s != "" {
			if rest := TrimLast(s); len(rest) >= len(s) || !strings.HasPrefix(s, rest) {
				t.Fatalf("TrimLast(%q) = %q", s, rest)
			}
		}
	})
}

func TestSanitize(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"style", "a\x1b[31mred\x07b", "aredb"},
		{"cursor movement", "x\x1b[?2026h\x1b[22;1H\x1b[2Ky", "xy"},
		{"tab", "a\tb", "a  b"},
		{"bidi override", "rm /tmp/x\u202egnihtemos\u202c", "rm /tmp/xgnihtemos"},
		{"bidi isolate", "a\u2066hidden\u2069b", "ahiddenb"},
		{"zero width space", "safe\u200b-command", "safe-command"},
		{"byte order mark", "\ufeffls -la", "ls -la"},
		{"C1 control", "a\u009bb", "ab"},
		{"tag characters", "cmd\U000E0041\U000E007F", "cmd"},
		{"line break", "line1\nline2", "line1\nline2"},
		{"plain text", "echo 'héllo wörld'", "echo 'héllo wörld'"},
	} {
		if got := Sanitize(tc.in); got != tc.want {
			t.Errorf("%s: Sanitize(%q) = %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}
