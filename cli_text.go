package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/adrianliechti/go-cli/internal/keys"
	"github.com/adrianliechti/go-cli/termtext"
)

// Text edits multiline text. Enter inserts a line, Ctrl+D submits, and
// Ctrl+C cancels. A bracketed paste is inserted as one edit.
func Text(label, placeholder string) (string, error) {
	return withRawMode(func(p *prompt) (string, error) {
		return p.text(label, placeholder)
	})
}

func (view *prompt) text(label, placeholder string) (string, error) {
	lines := strings.Split(placeholder, "\n")
	current := len(lines) - 1
	offset := 0

	view.write(escHideCursor)
	defer view.write(escShowCursor)

	for {
		view.start()
		if label != "" && view.height > 1 {
			view.line(themeAccent(bold(label)) + " " + themeSubtle("(Ctrl+D to submit)"))
		}
		var end int
		offset, end = window(len(lines), current, offset, view.height-view.lines)
		for i := offset; i < end; i++ {
			number := themeMuted(fmt.Sprintf("%2d │ ", i+1))
			line := strings.ReplaceAll(lines[i], "\t", "    ")
			if i == current {
				line = tailText(line, view.width-termtext.Width(number)-1)
				view.line(number + themeText(line) + themeSubtle("█"))
			} else {
				view.line(number + themeText(line))
			}
		}

		event, err := view.read()
		if err != nil {
			return "", err
		}
		switch event.Key {
		case keys.CtrlD:
			result := strings.Join(lines, "\n")
			view.clear()
			if label != "" {
				view.line(themeAccent(bold(label)))
			}
			preview := termtext.Truncate(singleLine(result), 60, "...")
			view.line(themeSuccess("> ") + themeText(preview))
			return result, nil
		case keys.Enter, keys.CtrlJ, keys.ShiftEnter, keys.AltEnter:
			lines, current = insertText(lines, current, "\n")
		case keys.Paste:
			lines, current = insertText(lines, current, event.Paste)
		case keys.Backspace:
			if lines[current] != "" {
				lines[current] = termtext.TrimLast(lines[current])
			} else if current > 0 {
				lines = slices.Delete(lines, current, current+1)
				current--
			}
		case keys.Up:
			current = max(0, current-1)
		case keys.Down:
			current = min(len(lines)-1, current+1)
		default:
			if event.Char >= 32 {
				lines[current] += string(event.Char)
			}
		}
	}
}

func insertText(lines []string, current int, text string) ([]string, int) {
	parts := strings.Split(text, "\n")
	lines[current] += parts[0]
	return slices.Insert(lines, current+1, parts[1:]...), current + len(parts) - 1
}

func MustText(label, placeholder string) string {
	return must(Text(label, placeholder))
}

var lineBreaks = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ")

func singleLine(s string) string {
	if !strings.ContainsAny(s, "\r\n\t") {
		return s
	}
	return lineBreaks.Replace(s)
}
