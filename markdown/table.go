package markdown

import (
	"strings"

	"github.com/adrianliechti/go-cli/ansi"
	"github.com/adrianliechti/go-cli/termtext"
)

// table splits a paragraph into the text before a table and the table, which
// starts at the first line followed by a row of dashes with as many cells.
func (p *blockParser) table(content string) (string, *Node) {
	if !strings.Contains(content, "-") || !strings.Contains(content, "\n") {
		return content, nil
	}
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
	for i := 1; i < len(lines); i++ {
		align := delimiterRow(lines[i])
		if align == nil {
			continue
		}
		header := splitRow(lines[i-1])
		if len(header) != len(align) {
			continue
		}
		table := &Node{Kind: Table, Align: align}
		for j, line := range lines[i-1:] {
			if j == 1 {
				continue
			}
			cells := splitRow(line)
			row := &Node{Kind: Row}
			for column := range align {
				cell := &Node{Kind: Cell}
				if column < len(cells) {
					cell.Children = p.inlines(cells[column])
				}
				row.Children = append(row.Children, cell)
			}
			table.Children = append(table.Children, row)
		}
		return strings.Join(lines[:i-1], "\n"), table
	}
	return content, nil
}

func delimiterRow(line string) []Align {
	if strings.Trim(line, "|-: \t") != "" || !strings.ContainsAny(line, "|:") {
		return nil
	}
	var align []Align
	for _, cell := range splitRow(line) {
		dashes := strings.TrimSuffix(strings.TrimPrefix(cell, ":"), ":")
		if dashes == "" || strings.Trim(dashes, "-") != "" {
			return nil
		}
		left, right := cell[0] == ':', cell[len(cell)-1] == ':'
		switch {
		case left && right:
			align = append(align, AlignCenter)
		case left:
			align = append(align, AlignLeft)
		case right:
			align = append(align, AlignRight)
		default:
			align = append(align, AlignNone)
		}
	}
	return align
}

// splitRow splits at every pipe without a backslash, even inside code.
func splitRow(line string) []string {
	line = strings.TrimPrefix(strings.Trim(line, " \t"), "|")
	var cells []string
	var cell strings.Builder
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\' && i+1 < len(line):
			i++
			if line[i] != '|' {
				cell.WriteByte('\\')
			}
			cell.WriteByte(line[i])
		case line[i] == '|':
			cells = append(cells, strings.Trim(cell.String(), " \t"))
			cell.Reset()
		default:
			cell.WriteByte(line[i])
		}
	}
	if rest := strings.Trim(cell.String(), " \t"); rest != "" || len(cells) == 0 {
		cells = append(cells, rest)
	}
	return cells
}

// table draws columns, or one labeled value per line if the columns would
// turn into narrow strips.
func (r *Renderer) table(table *Node, width int) []string {
	columns := len(table.Align)
	rows := make([][]string, len(table.Children))
	widths := make([]int, columns)
	for i, row := range table.Children {
		style := ""
		if i == 0 {
			style = ansi.Bold
		}
		for column, cell := range row.Children {
			text := r.text(cell, style)
			rows[i] = append(rows[i], text)
			widths[column] = max(widths[column], termtext.Width(text))
		}
	}
	const gap = 3 // " │ "
	if !fit(widths, width-gap*(columns-1)) {
		return r.records(rows, width)
	}

	var lines []string
	for i, row := range rows {
		cells := make([][]string, columns)
		height := 0
		for column, text := range row {
			cells[column] = termtext.Wrap(text, max(widths[column], 1))
			height = max(height, len(cells[column]))
		}
		if height > 4 {
			return r.records(rows, width)
		}
		for line := range height {
			var out strings.Builder
			for column, cell := range cells {
				if column > 0 {
					out.WriteString(styled(r.Theme.Border, " │ "))
				}
				text := ""
				if line < len(cell) {
					text = cell[line]
				}
				out.WriteString(align(text, widths[column], table.Align[column]))
			}
			lines = append(lines, out.String())
		}
		if i == 0 {
			var out strings.Builder
			for column, width := range widths {
				if column > 0 {
					out.WriteString("─┼─")
				}
				out.WriteString(strings.Repeat("─", width))
			}
			lines = append(lines, styled(r.Theme.Border, out.String()))
		}
	}
	return lines
}

// fit narrows the widest columns until they fit. It reports false if that
// takes columns of less than ten cells.
func fit(widths []int, space int) bool {
	total, least := 0, 0
	for i, width := range widths {
		widths[i] = min(width, max(space, 0))
		total += widths[i]
		least += min(width, 10)
	}
	if least > space {
		return false
	}
	for ; total > space; total-- {
		widest := 0
		for i, width := range widths {
			if width > widths[widest] {
				widest = i
			}
		}
		widths[widest]--
	}
	return true
}

func align(text string, width int, align Align) string {
	space := width - termtext.Width(text)
	left := 0
	switch align {
	case AlignRight:
		left = space
	case AlignCenter:
		left = space / 2
	}
	return strings.Repeat(" ", max(left, 0)) + text + strings.Repeat(" ", max(space-left, 0))
}

func (r *Renderer) records(rows [][]string, width int) []string {
	var lines []string
	for i, row := range rows[1:] {
		if i > 0 {
			lines = append(lines, "")
		}
		for column, value := range row {
			lines = append(lines, termtext.Wrap(rows[0][column]+": "+value, width)...)
		}
	}
	if len(rows) == 1 {
		for _, label := range rows[0] {
			lines = append(lines, termtext.Wrap(label, width)...)
		}
	}
	return lines
}
