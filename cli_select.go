package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/adrianliechti/go-cli/termtext"
)

// Choice associates a value with a searchable label and optional detail.
// Keywords are searched but never displayed. Checked preselects an enabled
// item in a multi-select picker. Disabled choices cannot be selected.
type Choice[T any] struct {
	Value       T
	Label       string
	Description string
	Keywords    string
	Checked     bool
	Disabled    bool
}

// Picker displays a searchable list. Values need not be comparable or unique.
// MaxRows limits the number of visible choices and defaults to eight.
type Picker[T any] struct {
	Label   string
	Items   []Choice[T]
	MaxRows int
}

// Select returns the highlighted value when the user presses Enter.
func (p Picker[T]) Select() (T, error) {
	indices, err := p.pick(false)
	if err != nil {
		var zero T
		return zero, err
	}
	return p.Items[indices[0]].Value, nil
}

// MultiSelect returns the checked values in their original order, including
// choices hidden by the current filter. Enter can submit an empty selection.
func (p Picker[T]) MultiSelect() ([]T, error) {
	indices, err := p.pick(true)
	if err != nil {
		return nil, err
	}
	return p.values(indices), nil
}

func (p Picker[T]) values(indices []int) []T {
	values := make([]T, len(indices))
	for i, idx := range indices {
		values[i] = p.Items[idx].Value
	}
	return values
}

func stringPicker(label string, items []string) Picker[string] {
	choices := make([]Choice[string], len(items))
	for i, item := range items {
		value, description := splitItem(item)
		choices[i] = Choice[string]{Label: value, Value: value, Description: description}
	}
	return Picker[string]{Label: label, Items: choices}
}

// Select lets the user pick one item, filtering as they type. An item may
// carry a description after a tab ("Wingman\tTCP 4242"). Select returns
// the original index and the value without the description.
func Select(label string, items []string) (int, string, error) {
	p := stringPicker(label, items)
	indices, err := p.pick(false)
	if err != nil {
		return 0, "", err
	}
	i := indices[0]
	return i, p.Items[i].Value, nil
}

func MustSelect(label string, items []string) (int, string) {
	index, value, err := Select(label, items)
	if err != nil {
		Fatal(err)
	}
	return index, value
}

// MultiSelect is like Select for multiple items. Space toggles a choice,
// Tab toggles and advances, and Enter returns the checked indices and values
// in their original order.
func MultiSelect(label string, items []string) ([]int, []string, error) {
	p := stringPicker(label, items)
	indices, err := p.pick(true)
	if err != nil {
		return nil, nil, err
	}
	return indices, p.values(indices), nil
}

func MustMultiSelect(label string, items []string) ([]int, []string) {
	indices, values, err := MultiSelect(label, items)
	if err != nil {
		Fatal(err)
	}
	return indices, values
}

// Keep the selection by source index. Filtering can reorder rows and hide
// items, and neither labels nor values are required to be distinct.
type pickerState[T any] struct {
	Picker[T]
	multi                      bool
	checked                    []bool
	count                      int
	search                     []string
	query                      string
	matches                    []int
	cursor, offset, labelWidth int
}

func newPickerState[T any](p Picker[T], multi bool) *pickerState[T] {
	if p.MaxRows <= 0 {
		p.MaxRows = 8
	}
	s := &pickerState[T]{
		Picker: p, multi: multi,
		checked: make([]bool, len(p.Items)),
		search:  make([]string, len(p.Items)),
		matches: make([]int, 0, len(p.Items)),
	}
	for i, item := range p.Items {
		if multi && item.Checked && !item.Disabled {
			s.checked[i] = true
			s.count++
		}
		s.search[i] = searchText(strings.TrimSpace(item.Label + " " + item.Description + " " + item.Keywords))
		s.labelWidth = max(s.labelWidth, termtext.Width(item.Label))
	}
	s.filter("")
	return s
}

func searchText(s string) string {
	return norm.NFC.String(strings.ToLower(termtext.Strip(s)))
}

func subsequence(s, query string) bool {
	for _, r := range query {
		i := strings.IndexRune(s, r)
		if i < 0 {
			return false
		}
		_, n := utf8.DecodeRuneInString(s[i:])
		s = s[i+n:]
	}
	return true
}

func (s *pickerState[T]) filter(query string) {
	s.query = query
	needle := searchText(query)
	s.matches = s.matches[:0]
	var contains, fuzzy []int
	for i, text := range s.search {
		switch {
		case strings.HasPrefix(text, needle):
			s.matches = append(s.matches, i)
		case strings.Contains(text, needle):
			contains = append(contains, i)
		case subsequence(text, needle):
			fuzzy = append(fuzzy, i)
		}
	}
	s.matches = append(s.matches, contains...)
	s.matches = append(s.matches, fuzzy...)
	s.cursor, s.offset = -1, 0
	s.move(1)
}

func (s *pickerState[T]) move(delta int) {
	step := 1
	if delta < 0 {
		step = -1
	}
	for i := s.cursor + step; delta != 0 && i >= 0 && i < len(s.matches); i += step {
		if !s.Items[s.matches[i]].Disabled {
			s.cursor = i
			delta -= step
		}
	}
}

func (s *pickerState[T]) selection() []int {
	if !s.multi && s.cursor >= 0 {
		return []int{s.matches[s.cursor]}
	}
	var indices []int
	for i, checked := range s.checked {
		if checked {
			indices = append(indices, i)
		}
	}
	return indices
}

// handle reports whether the selection is ready to submit.
func (s *pickerState[T]) handle(event keyEvent, rows int) bool {
	switch event.key {
	case keyEnter:
		return s.multi || s.cursor >= 0
	case keyUp:
		s.move(-1)
	case keyDown:
		s.move(1)
	case keyPageUp:
		s.move(-rows)
	case keyPageDown:
		s.move(rows)
	case keyHome:
		s.move(-len(s.matches))
	case keyEnd:
		s.move(len(s.matches))
	case keySpace, keyTab:
		if s.multi && s.cursor >= 0 {
			i := s.matches[s.cursor]
			s.checked[i] = !s.checked[i]
			if s.checked[i] {
				s.count++
			} else {
				s.count--
			}
			if event.key == keyTab {
				s.move(1)
			}
		} else if !s.multi && event.key == keySpace {
			s.filter(s.query + " ")
		}
	case keyBackspace:
		s.filter(termtext.TrimLast(s.query))
	case keyEscape, keyCtrlU:
		s.filter("")
	case keyPaste:
		s.filter(s.query + strings.Join(strings.Fields(event.paste), " "))
	default:
		if event.char >= 32 {
			s.filter(s.query + string(event.char))
		}
	}
	return false
}

func (s *pickerState[T]) row(i, width int) string {
	idx := s.matches[i]
	item := s.Items[idx]
	mark, style := "  ", themeText
	if i == s.cursor {
		mark, style = "› ", themeSuccess
	}
	if s.multi {
		if s.checked[idx] {
			mark += "[x] "
		} else {
			mark += "[ ] "
		}
	}
	if item.Disabled {
		return themeMuted(mark + item.Label + " (disabled)")
	}
	label := item.Label
	if item.Description != "" {
		label = pad(label, min(s.labelWidth, width/2))
		return style(mark+label) + "  " + themeMuted(item.Description)
	}
	return style(mark + label)
}

func (s *pickerState[T]) draw(view *prompt) int {
	view.start()
	if view.height > 1 {
		title := markAsk() + " " + themeAccent(bold(s.Label))
		if s.query != "" {
			title += "  " + themeMuted("filter: ") + themeText(s.query)
		}
		view.line(title)
	}
	rows := min(s.MaxRows, max(1, view.height-view.lines-1))
	start, end := window(len(s.matches), s.cursor, s.offset, rows)
	s.offset = start
	for i := start; i < end; i++ {
		view.line(s.row(i, view.width))
	}
	if len(s.matches) == 0 {
		view.line(themeMuted("  no matches"))
	}
	var hints []string
	if len(s.matches) > rows {
		hints = append(hints, pageInfo(start, end, len(s.matches)))
	}
	if s.multi {
		hints = append(hints, fmt.Sprintf("%d selected", s.count), "Space toggle", "Tab toggle and advance", "Enter submit")
	}
	if len(hints) > 0 {
		view.line(themeMuted("  " + strings.Join(hints, " • ")))
	}
	return rows
}

func (p Picker[T]) pick(multi bool) ([]int, error) {
	if !slices.ContainsFunc(p.Items, func(item Choice[T]) bool { return !item.Disabled }) {
		return nil, errors.New("no items to select")
	}
	return withRawMode(newPickerState(p, multi).run)
}

func (s *pickerState[T]) run(view *prompt) ([]int, error) {
	view.write(escHideCursor)
	defer view.write(escShowCursor)
	for {
		rows := s.draw(view)
		event, err := view.read()
		if err != nil {
			return nil, err
		}
		if s.handle(event, rows) {
			indices := s.selection()
			labels := make([]string, len(indices))
			for i, idx := range indices {
				labels[i] = s.Items[idx].Label
			}
			view.answered(s.Label, strings.Join(labels, ", "))
			return indices, nil
		}
	}
}
