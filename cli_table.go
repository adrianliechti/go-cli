package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/adrianliechti/go-cli/termtext"
)

// Box drawing characters
const (
	boxTopLeft     = "┌"
	boxTopRight    = "┐"
	boxBottomLeft  = "└"
	boxBottomRight = "┘"
	boxHorizontal  = "─"
	boxVertical    = "│"
	boxTopTee      = "┬"
	boxBottomTee   = "┴"
	boxLeftTee     = "├"
	boxRightTee    = "┤"
	boxCross       = "┼"
)

// Table prints a grid with columns sized in display cells.
func Table(headers []string, rows [][]string) {
	writeTable(os.Stdout, headers, rows)
}

func writeTable(out io.Writer, headers []string, rows [][]string) {
	if len(headers) == 0 {
		return
	}

	// Calculate column widths
	colWidths := make([]int, len(headers))
	for i, h := range headers {
		colWidths[i] = termtext.Width(singleLine(h))
	}
	for _, row := range rows {
		for i, cell := range row {
			if i < len(colWidths) {
				colWidths[i] = max(colWidths[i], termtext.Width(singleLine(cell)))
			}
		}
	}

	// Add padding
	for i := range colWidths {
		colWidths[i] += 2
	}

	// Build horizontal lines
	buildLine := func(left, mid, right, fill string) string {
		var sb strings.Builder
		sb.WriteString(left)
		for i, w := range colWidths {
			sb.WriteString(strings.Repeat(fill, w))
			if i < len(colWidths)-1 {
				sb.WriteString(mid)
			}
		}
		sb.WriteString(right)
		return sb.String()
	}

	topLine := buildLine(boxTopLeft, boxTopTee, boxTopRight, boxHorizontal)
	midLine := buildLine(boxLeftTee, boxCross, boxRightTee, boxHorizontal)
	bottomLine := buildLine(boxBottomLeft, boxBottomTee, boxBottomRight, boxHorizontal)

	// Build row - calculate padding before styling to handle ANSI codes correctly
	buildRow := func(cells []string, isHeader bool) string {
		var sb strings.Builder
		sb.WriteString(themeMuted(boxVertical))
		for i, w := range colWidths {
			cell := ""
			if i < len(cells) {
				cell = singleLine(cells[i])
			}
			// Calculate padding based on visible width (before styling)
			visibleWidth := termtext.Width(cell)
			padding := max(w-visibleWidth-1, 0)

			// Build the cell: space + styled content + padding spaces
			sb.WriteString(" ")
			if isHeader {
				sb.WriteString(bold(themeAccent(cell)))
			} else {
				sb.WriteString(themeText(cell))
			}
			sb.WriteString(strings.Repeat(" ", padding))
			sb.WriteString(themeMuted(boxVertical))
		}
		return sb.String()
	}

	// Print table
	fmt.Fprintln(out, themeMuted(topLine))
	fmt.Fprintln(out, buildRow(headers, true))
	fmt.Fprintln(out, themeMuted(midLine))
	for _, row := range rows {
		fmt.Fprintln(out, buildRow(row, false))
	}
	fmt.Fprintln(out, themeMuted(bottomLine))
}
