package termtext

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestClusterLen(t *testing.T) {
	if clusterLen("") != 0 || clusterLen("\xffx") != 1 {
		t.Fatal("empty or malformed UTF-8")
	}
	for _, want := range []string{"A", "\r\n", "e\u0301", "🏳️‍🌈", "🇨🇭", "👩🏽‍💻", "क्ष", "각", "界"} {
		if got := clusterLen(want + "a"); got != len(want) {
			t.Errorf("clusterLen(%q) = %d, want %d", want, got, len(want))
		}
	}
}

// The UCD's auxiliary/GraphemeBreakTest.txt with per-case comments removed.
func TestUnicode(t *testing.T) {
	b, err := os.ReadFile("testdata/GraphemeBreakTest.txt")
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(string(b), "\n") {
		line, _, _ = strings.Cut(line, "#")
		var s strings.Builder
		var want, got []int
		for v := range strings.FieldsSeq(line) {
			switch v {
			case "÷":
				if s.Len() > 0 {
					want = append(want, s.Len())
				}
			case "×":
			default:
				r, err := strconv.ParseInt(v, 16, 32)
				if err != nil {
					t.Fatal(err)
				}
				s.WriteRune(rune(r))
			}
		}
		for n := 0; n < s.Len(); {
			n += clusterLen(s.String()[n:])
			got = append(got, n)
		}
		if !slices.Equal(got, want) {
			t.Errorf("line %d: %s: got %v, want %v", i+1, line, got, want)
		}
		prev := 0
		for _, end := range want {
			if prefix := TrimLast(s.String()[:end]); len(prefix) != prev {
				t.Errorf("line %d: TrimLast(%q) = %q, want length %d", i+1, s.String()[:end], prefix, prev)
			}
			prev = end
		}
	}
}

func BenchmarkClusterLen(b *testing.B) {
	for name, s := range map[string]string{"ASCII": "An ordinary chat message. ", "Mixed": "Hello 👩🏽‍💻, Grüezi 🇨🇭. こんにちは。"} {
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(s)))
			for b.Loop() {
				for rest := s; len(rest) > 0; {
					rest = rest[clusterLen(rest):]
				}
			}
		})
	}
}
