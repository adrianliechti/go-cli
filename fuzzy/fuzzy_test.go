package fuzzy_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/adrianliechti/go-cli/fuzzy"
)

func TestFind(t *testing.T) {
	for _, tc := range []struct {
		query string
		items []string
		want  []int
	}{
		{"gc", []string{"magic", "Go CLI", "GC flags", "debugGC", "gc", "git/commit", "gc", "C Go"}, []int{4, 6, 2, 3, 1, 5, 0}},
		{"gg", []string{"gag", "google git", "go-go", "g"}, []int{1, 2, 0}},
		{"abc", []string{"ab c", "a b c", "x/a-b.c", "acb", "abcd"}, []int{4, 1, 2, 0}},
		{"e\u0301", []string{"E", "cafÉ", "\x1b[31mÉcole\x1b[0m", "e\u0301"}, []int{3, 2, 1}},
		{"東京", []string{"東西京", "東京都", "京東", "東京"}, []int{3, 1, 0}},
		{"🎉🎉", []string{"🎉", "🎉!🎉", "🎉🎉"}, []int{2, 1}},
		{"31", []string{"\x1b[31mred\x1b[0m", "31"}, []int{1}},
		{"", []string{"z", "", "a"}, []int{0, 1, 2}},
		{"absent", nil, nil},
	} {
		got := fuzzy.Find(tc.query, tc.items)
		if !slices.Equal(got, tc.want) {
			t.Errorf("Find(%q, %q) = %v, want %v", tc.query, tc.items, got, tc.want)
		}
	}
}

func TestIndex(t *testing.T) {
	type choice struct{ name, keyword string }
	items := []choice{{"Zürich", "Europe"}, {"Lima", "Peru"}, {"Lima", "LIM"}}
	calls := 0
	index := fuzzy.NewFunc(items, func(c choice) string {
		calls++
		return c.name + " " + c.keyword
	})
	items[0].keyword = ""
	got := index.Find("Lima")
	if !slices.Equal(got, []int{1, 2}) || !slices.Equal(index.Find("Euro"), []int{0}) {
		t.Fatal("search lost a duplicate label or a keyword")
	}
	got[0] = -1
	if !slices.Equal(index.Find("Lima"), []int{1, 2}) || calls != len(items) {
		t.Fatal("query modified the index or recomputed its search text")
	}
}

func FuzzFind(f *testing.F) {
	f.Add("Hello, world", "hw")
	f.Add("Zürich", "ZÜ")
	f.Add("aaa", "aaaa")
	f.Fuzz(func(t *testing.T, label, query string) {
		found := len(fuzzy.Find(query, []string{label})) == 1
		want := []rune(fuzzy.Normalize(query))
		for _, r := range fuzzy.Normalize(label) {
			if len(want) > 0 && r == want[0] {
				want = want[1:]
			}
		}
		if found != (len(want) == 0) {
			t.Fatalf("Find(%q, %q) matched=%v", query, label, found)
		}
	})
}

func BenchmarkIndex(b *testing.B) {
	items := make([]string, 10_000)
	for i := range items {
		items[i] = fmt.Sprintf("project/%d/controller_test.go", i)
	}
	index := fuzzy.New(items)
	for _, query := range strings.Fields("pr ct missing") {
		b.Run(query, func(b *testing.B) {
			for b.Loop() {
				index.Find(query)
			}
		})
	}
}
