package paste

import "testing"

func TestText(t *testing.T) {
	for raw, want := range map[string]string{
		"one\r\ntwo\rthree\nfour\r\n":    "one\ntwo\nthree\nfour\n",
		"\ta\x03\x7f\u0085b":             "\tab",
		"\x1b[31mred\x1b[0m":             "red",
		"\x1b]8;;http://x\aa\x1b]8;;\ab": "ab",
		"a\x1b]0;open\nnext":             "a\nnext",
		"世界 👩‍💻":                         "世界 👩‍💻",
	} {
		if got := Text(raw); got != want {
			t.Errorf("Text(%q) = %q, want %q", raw, got, want)
		}
	}
}
