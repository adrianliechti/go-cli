package readline

import (
	"fmt"
	"io"
	"strings"

	"github.com/adrianliechti/go-cli/termtext"
	"github.com/adrianliechti/go-cli/tty"
)

// view draws a prompt and the text after it, over as many rows as they need.
type view struct {
	out  io.Writer
	size func() (tty.Size, bool)

	// What the screen shows, and the position of the cursor in it.
	drawn        bool
	prompt, text string
	pos, width   int
	row, col     int
}

func (v *view) write(s string) { io.WriteString(v.out, s) }

// start begins on a line of its own. If the cursor is not at the start of a
// line, the mark stays as the end of that line and the spaces wrap. Otherwise
// the cursor is still on the same line, which is cleared.
func (v *view) start() {
	size, ok := v.size()
	if !ok {
		size.Width = 80
	}
	v.write("\x1b[?2004h\x1b[2m⏎\x1b[0m" + strings.Repeat(" ", size.Width-1) + "\r\x1b[J")
}

func (v *view) draw(prompt, text string, pos int) {
	size, ok := v.size()
	if !ok {
		size = tty.Size{Width: 80, Height: 24}
	}
	same := v.drawn && v.prompt == prompt && v.width == size.Width
	if same && v.text == text && v.pos == pos {
		return
	}
	// Most of the time a character is added at the end.
	if added, ok := strings.CutPrefix(text, v.text); ok && same && v.pos == len(v.text) && pos == len(text) &&
		len(added) == 1 && added[0] >= ' ' && added[0] < 0x7f && v.col+1 < size.Width {
		v.write(added)
		v.text, v.pos, v.col = text, pos, v.col+1
		return
	}

	if v.drawn && v.width != size.Width {
		// The terminal has wrapped the rows again.
		_, v.row, _ = layout(v.prompt, v.text, v.pos, size.Width)
	}
	rows, row, col := layout(prompt, text, pos, size.Width)
	if len(rows) > size.Height {
		from := max(0, min(row-size.Height/2, len(rows)-size.Height))
		rows, row = rows[from:from+size.Height], row-from
	}
	var out strings.Builder
	if v.row > 0 {
		fmt.Fprintf(&out, "\x1b[%dA", v.row)
	}
	out.WriteString("\r\x1b[J")
	for i, r := range rows {
		out.WriteString(r.text)
		switch last := i == len(rows)-1; {
		case !last && !r.wrapped:
			out.WriteString("\r\n")
		case !last && rows[i+1].text == "":
			out.WriteString(" \r") // terminals wrap with the next character
		}
	}
	if up := len(rows) - 1 - row; up > 0 || col != termtext.Width(rows[row].text) {
		if up > 0 {
			fmt.Fprintf(&out, "\x1b[%dA", up)
		}
		out.WriteString("\r")
		if col > 0 {
			fmt.Fprintf(&out, "\x1b[%dC", col)
		}
	}
	v.write(out.String())
	*v = view{out: v.out, size: v.size, drawn: true, prompt: prompt, text: text, pos: pos, width: size.Width, row: row, col: col}
}

// row is a part of the text that fits on the screen. If it is wrapped, the next
// row goes on without a line break.
type row struct {
	text    string
	wrapped bool
}

// layout breaks text into rows and finds the cursor in them.
func layout(prompt, text string, pos, width int) (rows []row, y, x int) {
	prompt = termtext.Truncate(prompt, width-1, "")
	line, used := prompt, termtext.Width(prompt)
	end := func(wrapped bool) {
		rows = append(rows, row{line, wrapped})
		line, used = "", 0
	}
	placed := false
	for i := 0; ; {
		if i >= pos && !placed {
			if used == width {
				end(true)
			}
			y, x, placed = len(rows), used, true
		}
		if i == len(text) {
			end(false)
			return rows, y, x
		}
		size, _ := termtext.Next(text[i:])
		if text[i] == '\n' {
			end(false)
			i += size
			continue
		}
		for shown, cells := range termtext.Graphemes(visible(text[i : i+size])) {
			if used+cells > width {
				end(true)
			}
			line += shown
			used += cells
		}
		i += size
	}
}

// visible returns what to show for a character. Nothing in a line may move the
// cursor or hide.
func visible(cluster string) string {
	switch c := cluster[0]; {
	case c == '\t':
		return "    "
	case c < ' ' || c == 0x7f:
		return "^" + string(rune(c^0x40))
	}
	if termtext.Width(termtext.Sanitize(cluster)) == 0 {
		return "\ufffd"
	}
	return strings.ToValidUTF8(cluster, "\ufffd")
}

const maxListed = 200

// list shows candidates below the text, without the bytes that they all start
// with. The text is drawn again after them.
func (v *view) list(candidates []string, skip int) {
	more := ""
	if len(candidates) > maxListed {
		more = fmt.Sprintf("... and %d more\r\n", len(candidates)-maxListed)
		candidates = candidates[:maxListed]
	}
	names, column := make([]string, len(candidates)), 0
	for i, candidate := range candidates {
		for cluster := range termtext.Graphemes(strings.TrimSpace(candidate[skip:])) {
			names[i] += visible(cluster)
		}
		names[i] = termtext.Truncate(names[i], v.width-1, "")
		column = max(column, termtext.Width(names[i])+2)
	}
	var out strings.Builder
	perRow := max(1, v.width/column)
	rows := (len(names) + perRow - 1) / perRow
	for y := range rows {
		for i := y; i < len(names); i += rows {
			if name := names[i]; i+rows < len(names) {
				out.WriteString(termtext.Pad(name, column))
			} else {
				out.WriteString(name)
			}
		}
		out.WriteString("\r\n")
	}
	v.draw(v.prompt, v.text, len(v.text))
	v.write("\r\n" + out.String() + more)
	v.drawn, v.row = false, 0
}
