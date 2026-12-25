// Adapted from Scout’s internal/grapheme package (see LICENSE).
// Extended grapheme clusters follow UAX #29, Unicode 17.0.0.

package termtext

import "unicode/utf8"

// Grapheme_Cluster_Break values and the extra properties in gen.go.
const (
	other = iota
	cr
	lf
	control
	extend
	zwj
	regional
	prepend
	spacingMark
	l
	v
	t
	lv
	lvt
)
const (
	classMask         = 15
	pictographic      = 16
	consonant         = 32
	indicExtend       = 64
	indicMask         = consonant | indicExtend
	linker            = indicMask
	emojiPresentation = 128
)

func property(r rune) byte { return classes[index[r>>8]][r&255] }

// clusterLen returns the byte length of the first cluster, zero for empty input.
// Call it at a cluster boundary. It allocates no space and reads at most
// one rune beyond the cluster.
func clusterLen(s string) int {
	// An ASCII second byte starts a new cluster except in CRLF.
	// It cannot continue a multi-byte first rune.
	if len(s) > 1 && s[1] < utf8.RuneSelf && s[0] != '\r' {
		return 1
	}
	return nextUnicode(s)
}

func nextUnicode(s string) int {
	if len(s) < 2 {
		return len(s)
	}
	r, i := utf8.DecodeRuneInString(s)
	p := property(r)
	prev := p & classMask
	emoji := p&pictographic != 0
	afterZWJ := false
	indic := p&indicMask == consonant
	linked := false
	oddRI := prev == regional
	for i < len(s) {
		r, n := utf8.DecodeRuneInString(s[i:])
		p = property(r)
		cur := p & classMask
		switch {
		case prev == cr && cur == lf: // GB3
			return i + n
		case prev >= cr && prev <= control || cur >= cr && cur <= control: // GB4, GB5
			return i
		case prev == l && (cur == l || cur == v || cur == lv || cur == lvt): // GB6
		case (prev == lv || prev == v) && (cur == v || cur == t): // GB7
		case (prev == lvt || prev == t) && cur == t: // GB8
		case cur == extend || cur == zwj || cur == spacingMark || prev == prepend: // GB9–9b
		case linked && p&indicMask == consonant: // GB9c
		case afterZWJ && p&pictographic != 0: // GB11
		case oddRI && cur == regional: // GB12, GB13
		default:
			return i
		}
		afterZWJ = emoji && cur == zwj
		emoji = p&pictographic != 0 || emoji && cur == extend
		oddRI = cur == regional && !oddRI
		switch p & indicMask {
		case indicExtend:
		case linker:
			linked = indic
		default:
			indic, linked = p&indicMask == consonant, false
		}
		prev = cur
		i += n
	}
	return i
}

// TrimLast drops the last extended grapheme cluster from plain text.
func TrimLast(s string) string {
	end := len(s)
	if end < 2 {
		return ""
	}
	// Two ASCII bytes are separated by a boundary except in CRLF.
	if s[end-1] < utf8.RuneSelf && s[end-2] < utf8.RuneSelf && s[end-1] != '\n' {
		return s[:end-1]
	}
	// Start at a known boundary. The suffix may include a whole run of
	// regional indicators or an arbitrarily long Indic or emoji sequence.
	start := end
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(s[:start])
		start -= size
		p := property(r)
		if p == other || p == cr || p == control {
			// A preceding Prepend also belongs to the last cluster.
			for start > 0 {
				r, size := utf8.DecodeLastRuneInString(s[:start])
				if property(r)&classMask != prepend {
					break
				}
				start -= size
			}
			break
		}
	}
	for {
		next := start + clusterLen(s[start:])
		if next == end {
			return s[:start]
		}
		start = next
	}
}
