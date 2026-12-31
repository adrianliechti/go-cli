package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/adrianliechti/go-cli/fuzzy"
	"github.com/adrianliechti/go-cli/termtext"
)

func press(keys ...any) []KeyEvent {
	var events []KeyEvent
	for _, key := range keys {
		switch key := key.(type) {
		case Key:
			events = append(events, KeyEvent{Key: key})
		case string:
			for _, r := range key {
				events = append(events, KeyEvent{Rune: r})
			}
		}
	}
	return events
}

func visible[T any](l *List[T], rows int) (items []int) {
	for _, item := range l.Visible(rows) {
		items = append(items, item)
	}
	return items
}

func TestListKeepsTheCursorVisible(t *testing.T) {
	l := List[string]{Items: strings.Split("abcdefghij", "")}
	for _, tc := range []struct {
		keys    []any
		current int
		visible []int
	}{
		{nil, 0, []int{0, 1, 2}},
		{[]any{KeyUp}, 0, []int{0, 1, 2}},
		{[]any{KeyDown, KeyDown, KeyDown}, 3, []int{1, 2, 3}},
		{[]any{KeyUp}, 2, []int{1, 2, 3}},
		{[]any{KeyPgDn}, 5, []int{3, 4, 5}},
		{[]any{KeyEnd, KeyDown}, 9, []int{7, 8, 9}},
		{[]any{KeyHome}, 0, []int{0, 1, 2}},
	} {
		for _, ev := range press(tc.keys...) {
			if !l.HandleKey(ev) {
				t.Fatalf("%v had no effect", ev)
			}
		}
		if got := visible(&l, 3); l.Current() != tc.current || !slices.Equal(got, tc.visible) {
			t.Errorf("%v: item %d of %v, want %d of %v", tc.keys, l.Current(), got, tc.current, tc.visible)
		}
	}
	if l.HandleKey(KeyEvent{Rune: 'a'}) || l.Len() != 10 {
		t.Error("a list without Find was searched")
	}
}

func TestListSearch(t *testing.T) {
	items := []string{"plan!", "model", "plans", "👩‍💻 play"}
	l := List[string]{Items: items, Disabled: func(s string) bool { return strings.HasSuffix(s, "!") }}
	l.Find = fuzzy.NewFunc(items, func(s string) string { return s }).Find
	for _, ev := range press("plan") {
		l.HandleKey(ev)
	}
	if l.Query != "plan" || l.Len() != 2 || l.Current() != 2 {
		t.Fatalf("query %q has %d matches and item %d", l.Query, l.Len(), l.Current())
	}
	l.Search("👩‍💻")
	l.HandleKey(KeyEvent{Key: KeyBackspace})
	if l.Query != "" || l.Len() != 4 || l.HandleKey(KeyEvent{Key: KeyBackspace}) {
		t.Fatalf("Backspace left %q and %d matches", l.Query, l.Len())
	}
	l.Search("none")
	l.HandleKey(KeyEvent{Key: KeyPgDn})
	if l.Current() != -1 || len(visible(&l, 3)) != 0 {
		t.Fatal("found an item without a match")
	}
	l.Search("")
	if l.Current() != 1 || !l.Select(3) || l.Current() != 3 || l.Select(4) {
		t.Fatalf("item %d after an empty search", l.Current())
	}
}

func TestScroll(t *testing.T) {
	var s Scroll
	s.Resize(4, 10)
	s.HandleMouse(MouseEvent{Kind: MouseWheel, WheelDelta: 1})
	if from, to := s.Thumb(); s.Offset != 3 || from != 1 || to != 2 || s.AtEnd() {
		t.Errorf("offset %d, thumb %d to %d", s.Offset, from, to)
	}
	s.HandleKey(KeyEvent{Key: KeyEnd})
	if from, to := s.Thumb(); s.Offset != 6 || from != 3 || to != 4 || !s.AtEnd() {
		t.Errorf("offset %d, thumb %d to %d", s.Offset, from, to)
	}
	s.Resize(4, 5)
	if s.Offset != 1 {
		t.Errorf("offset %d after rows went away", s.Offset)
	}
	s.Resize(8, 5)
	if from, to := s.Thumb(); s.Offset != 0 || from != to {
		t.Errorf("offset %d, thumb %d to %d without need", s.Offset, from, to)
	}
}

func TestOverlay(t *testing.T) {
	frame := []string{"aaaaaaaa", "\x1b[31mbbbbbbbb\x1b[0m", "日本語日"}
	got := Overlay(frame, []string{"12", "long"}, Rect{X: 3, Y: 1, Width: 2, Height: 3})
	for i, want := range []string{"aaaaaaaa", "bbb12bbb", "日 l… 日", "     "} {
		if plain := termtext.Strip(got[i]); plain != want {
			t.Errorf("line %d = %q, want %q", i, plain, want)
		}
	}
	if frame[1] != "\x1b[31mbbbbbbbb\x1b[0m" {
		t.Error("changed the frame below")
	}
	if !strings.Contains(got[1], "\x1b[31mbbb\x1b[0m") {
		t.Errorf("lost the style below: %q", got[1])
	}
}

func TestBoxAndCenter(t *testing.T) {
	box := Box([]string{"a", "too long"}, "Title", 9, "")
	want := "╭─ Ti… ─╮\n│ a     │\n│ too … │\n╰───────╯"
	if got := termtext.Strip(strings.Join(box, "\n")); got != want {
		t.Errorf("got\n%s", got)
	}
	for width := range 12 {
		for _, line := range Box([]string{"text"}, "Title", max(width, 4), "") {
			if termtext.Width(line) != max(width, 4) {
				t.Errorf("width %d: %q", width, line)
			}
		}
	}
	area := Center(10, 4, 20, 3)
	if area != (Rect{X: 5, Y: 0, Width: 10, Height: 3}) {
		t.Errorf("area = %+v", area)
	}
	if !area.Contains(MouseEvent{X: 6, Y: 1}) || area.Contains(MouseEvent{X: 5, Y: 1}) || area.Contains(MouseEvent{X: 16, Y: 1}) {
		t.Error("mouse positions count from 1")
	}
}

func ExampleList() {
	fruits := []string{"Apple", "Banana", "Cherry"}
	list := List[string]{Items: fruits, Find: fuzzy.NewFunc(fruits, func(s string) string { return s }).Find}
	list.HandleKey(KeyEvent{Rune: 'n'})
	for _, item := range list.Visible(5) {
		fmt.Println(item == list.Current(), fruits[item])
	}
	// Output: true Banana
}
