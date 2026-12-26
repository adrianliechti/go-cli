// Package fuzzy searches terminal labels and returns their original indices.
package fuzzy

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/adrianliechti/go-cli/termtext"
)

// Normalize removes ANSI escapes, lowercases text and composes Unicode
// characters so, for example, both spellings of "é" compare equally.
func Normalize(s string) string {
	return norm.NFC.String(strings.ToLower(termtext.Strip(s)))
}

// Find returns matching indices, best first. Exact matches come before
// prefixes, substrings, initials and other ordered subsequences. Ties retain
// input order. An empty query matches every item, including empty labels.
func Find(query string, items []string) []int {
	return find(query, items, false)
}

// Index holds a snapshot of the normalized search text for repeated queries.
// It can be searched concurrently.
type Index struct {
	labels []string
}

// New prepares a list for repeated searches.
func New(items []string) *Index {
	return NewFunc(items, func(s string) string { return s })
}

// NewFunc prepares a list of arbitrary items. text produces each item's
// searchable string, which can include descriptions or hidden keywords.
func NewFunc[T any](items []T, text func(T) string) *Index {
	labels := make([]string, len(items))
	for i, item := range items {
		labels[i] = Normalize(text(item))
	}
	return &Index{labels: labels}
}

// Find searches the index using the same ranking as [Find].
func (idx *Index) Find(query string) []int {
	return find(query, idx.labels, true)
}

const (
	noMatch = iota
	exact
	prefix
	substring
	initials
	ordered
)

func find(query string, labels []string, normalized bool) []int {
	query = Normalize(query)
	if query == "" {
		all := make([]int, len(labels))
		for i := range all {
			all[i] = i
		}
		return all
	}

	// Count each rank, then scatter into a single result slice in input
	// order. A byte per candidate avoids growing and sorting match lists.
	var ranks []byte
	var next [ordered + 1]int
	for i, label := range labels {
		if !normalized {
			label = Normalize(label)
		}
		r := rank(label, query)
		if r == noMatch {
			continue
		}
		if ranks == nil {
			ranks = make([]byte, len(labels))
		}
		ranks[i] = r
		next[r]++
	}
	if ranks == nil {
		return nil
	}
	total := 0
	for i, count := range next {
		next[i] = total
		total += count
	}
	matches := make([]int, total)
	for i, r := range ranks {
		if r != noMatch {
			matches[next[r]] = i
			next[r]++
		}
	}
	return matches
}

func rank(label, query string) byte {
	switch {
	case label == query:
		return exact
	case strings.HasPrefix(label, query):
		return prefix
	case strings.Contains(label, query):
		return substring
	case !subsequence(label, query, false):
		return noMatch
	case subsequence(label, query, true):
		return initials
	default:
		return ordered
	}
}

// For initials, skip occurrences inside words. A later word can still
// supply the requested letter, as in "google git" for "gg".
func subsequence(label, query string, onlyInitials bool) bool {
	pos := 0
	for _, r := range query {
		for {
			offset := strings.IndexRune(label[pos:], r)
			if offset < 0 {
				return false
			}
			i := pos + offset
			_, n := utf8.DecodeRuneInString(label[i:])
			pos = i + n
			if !onlyInitials || i == 0 {
				break
			}
			prev, _ := utf8.DecodeLastRuneInString(label[:i])
			if !unicode.IsLetter(prev) && !unicode.IsNumber(prev) {
				break
			}
		}
	}
	return true
}
