package cli

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/adrianliechti/go-cli/internal/keys"
	"github.com/adrianliechti/go-cli/termtext"
)

func TestPickerMultiSelectByIndex(t *testing.T) {
	p := Picker[[]string]{
		Items: []Choice[[]string]{
			{Label: "Duplicate", Value: []string{"A"}},
			{Label: "Disabled", Value: []string{"B"}, Disabled: true, Checked: true},
			{Label: "Duplicate", Value: []string{"C"}, Keywords: "third"},
			{Label: "Café", Value: []string{"D"}, Checked: true},
		},
	}
	s := newPickerState(p, true)
	if s.count != 1 || !slices.Equal(s.selection(), []int{3}) {
		t.Fatalf("initial selection = %v", s.selection())
	}
	s.handle(keys.Event{Key: keys.Paste, Paste: "THIRD\n"}, 2)
	s.handle(keys.Event{Key: keys.Space}, 2)
	s.handle(keys.Event{Key: keys.Escape}, 2)
	s.handle(keys.Event{Key: keys.Tab}, 2)
	if s.cursor != 2 || s.count != 3 {
		t.Fatalf("tab: cursor %d, count %d", s.cursor, s.count)
	}
	s.filter("Cafe\u0301")
	if !slices.Equal(s.matches, []int{3}) || !s.handle(keys.Event{Key: keys.Enter}, 2) {
		t.Fatalf("filtered matches = %v", s.matches)
	}
	if got := p.values(s.selection()); !reflect.DeepEqual(got, [][]string{{"A"}, {"C"}, {"D"}}) {
		t.Errorf("selection = %v", got)
	}
	if p.Items[0].Checked || p.Items[2].Checked {
		t.Fatal("modified picker defaults")
	}
}

func TestPickerSearchAndNavigation(t *testing.T) {
	p := stringPicker("Servers", []string{"Backup", "Zürich\tEurope", "EU West", "Zurich\tEucalyptus", "👨‍👩‍👧‍👦", "Über uns"})
	s := newPickerState(p, false)
	s.filter("eu")
	if !slices.Equal(s.matches, []int{2, 1, 3, 5}) {
		t.Fatalf("expected prefix, substrings, then subsequence, got %v", s.matches)
	}
	s.handle(keys.Event{Key: keys.PageDown}, 2)
	if v := p.values(s.selection()); !slices.Equal(v, []string{"Zurich"}) {
		t.Fatal(v)
	}
	for _, tc := range []struct{ key, index int }{
		{keys.End, 3}, {keys.PageUp, 1}, {keys.Home, 0}, {keys.Up, 0}, {keys.Down, 1},
	} {
		s.handle(keys.Event{Key: tc.key}, 2)
		if s.cursor != tc.index {
			t.Fatalf("key %d, want row %d, got %d", tc.key, tc.index, s.cursor)
		}
	}
	s.handle(keys.Event{Key: keys.Escape}, 2)
	s.handle(keys.Event{Key: keys.Paste, Paste: "👨‍👩‍👧‍👦"}, 2)
	s.handle(keys.Event{Key: keys.Backspace}, 2)
	if s.query != "" || len(s.matches) != len(p.Items) {
		t.Fatalf("Backspace: %q %v", s.query, s.matches)
	}
	s.filter("not here")
	if s.handle(keys.Event{Key: keys.Enter}, 2) {
		t.Error("accepted an empty single-select filter")
	}
	s.filter("Zürich")
	if !strings.Contains(termtext.Strip(s.row(0, 80)), "Europe") || p.Items[s.selection()[0]].Value != "Zürich" {
		t.Fatal("description must be displayed separately from the result")
	}
}

func TestPickerDisabledAndEmpty(t *testing.T) {
	p := Picker[int]{Items: []Choice[int]{{Label: "offline", Disabled: true}}}
	if _, err := p.Select(); err == nil {
		t.Error("opened a picker with only disabled choices")
	}
	p.Items = append(p.Items, Choice[int]{Label: "online"})
	for _, multi := range []bool{false, true} {
		s := newPickerState(p, multi)
		s.filter("offline")
		s.handle(keys.Event{Key: keys.Space, Char: ' '}, 2)
		if len(s.selection()) != 0 || s.handle(keys.Event{Key: keys.Enter}, 2) != multi {
			t.Errorf("disabled item, multi=%v: %v", multi, s.selection())
		}
	}
	if _, _, err := MultiSelect("empty", nil); err == nil {
		t.Error("opened an empty multi-select picker")
	}
}

func TestPickerPrompt(t *testing.T) {
	items := []string{"Red\tRouge", "Orange", "Yellow", "Green", "Blue", "Purple"}
	s := newPickerState(stringPicker("Colors", items), true)
	p, out := scriptedPrompt("\x1b[F \x1b[H\t" + pasted("bl\n") + " \r")
	got, err := s.run(p)
	if err != nil || !slices.Equal(got, []int{0, 4, 5}) {
		t.Fatalf("multi-select = %v, %v", got, err)
	}
	if summary := termtext.Strip(out.String()); !strings.HasSuffix(summary, "Colors  Red, Blue, Purple\r\n") || !strings.Contains(summary, "1–4 of 6") {
		t.Errorf("prompt summary = %q", summary)
	}
	p, _ = scriptedPrompt("missing\r\x1broUge\r")
	if got, err := newPickerState(stringPicker("Colors", items), false).run(p); err != nil || !slices.Equal(got, []int{0}) {
		t.Fatalf("select = %v, %v", got, err)
	}
}
