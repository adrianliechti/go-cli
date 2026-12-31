package tui

import (
	"iter"

	"github.com/adrianliechti/go-cli/termtext"
)

// List moves a cursor over items that can be searched and scrolled. The
// numbers of items refer to the full list.
type List[T any] struct {
	Items []T

	// Find returns the items for a query in the order to show them, like the
	// Find method of a fuzzy.Index. Without it, typing has no effect.
	Find func(query string) []int

	// Disabled marks items that the cursor passes but cannot start on.
	Disabled func(item T) bool

	Scroll Scroll
	Query  string

	matches []int // nil for all
	cursor  int
}

// Len returns the number of matches.
func (l *List[T]) Len() int {
	if l.matches == nil {
		return len(l.Items)
	}
	return len(l.matches)
}

// Match returns the number of the item in a row of the matches.
func (l *List[T]) Match(row int) int {
	if l.matches == nil {
		return row
	}
	return l.matches[row]
}

// Current returns the number of the item under the cursor, or -1 without a
// match.
func (l *List[T]) Current() int {
	if l.cursor < 0 || l.cursor >= l.Len() {
		return -1
	}
	return l.Match(l.cursor)
}

// Row returns the position of the cursor among the matches.
func (l *List[T]) Row() int { return l.cursor }

// Move moves the cursor by a number of rows and stops at either end.
func (l *List[T]) Move(rows int) {
	l.cursor = max(min(l.cursor+rows, l.Len()-1), 0)
}

// Select moves the cursor to an item if it is among the matches.
func (l *List[T]) Select(item int) bool {
	for row := range l.Len() {
		if l.Match(row) == item {
			l.cursor = row
			return true
		}
	}
	return false
}

// Search changes the query and moves the cursor to the first match that is
// not disabled.
func (l *List[T]) Search(query string) {
	l.Query, l.matches = query, nil
	if query != "" && l.Find != nil {
		l.matches = append([]int{}, l.Find(query)...)
	}
	l.cursor, l.Scroll.Offset = 0, 0
	for row := range l.Len() {
		if l.Disabled == nil || !l.Disabled(l.Items[l.Match(row)]) {
			l.cursor = row
			break
		}
	}
}

// Visible scrolls to the cursor and yields the rows to draw: the position in
// the window and the number of the item.
func (l *List[T]) Visible(rows int) iter.Seq2[int, int] {
	l.Scroll.Resize(rows, l.Len())
	l.Scroll.Show(l.cursor)
	return func(yield func(int, int) bool) {
		for row := range min(rows, l.Len()) {
			if !yield(row, l.Match(l.Scroll.Offset+row)) {
				return
			}
		}
	}
}

// HandleKey moves the cursor and edits the query. It reports whether it
// used the key.
func (l *List[T]) HandleKey(ev KeyEvent) bool {
	if rows, ok := movement(ev, l.Scroll.Rows, l.Len()); ok {
		l.Move(rows)
		return true
	}
	switch {
	case l.Find == nil:
		return false
	case ev.Key == KeyRune && !ev.Alt:
		l.Search(l.Query + string(ev.Rune))
	case ev.Key == KeyBackspace && l.Query != "":
		l.Search(termtext.TrimLast(l.Query))
	default:
		return false
	}
	return true
}

// HandleMouse moves the cursor with the wheel.
func (l *List[T]) HandleMouse(ev MouseEvent) bool {
	if ev.Kind != MouseWheel {
		return false
	}
	l.Move(3 * ev.WheelDelta)
	return true
}
