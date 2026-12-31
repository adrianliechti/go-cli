package tui

import (
	"math"
	"strings"

	"github.com/adrianliechti/go-cli/termtext"
)

// Rect is an area of the screen, counted from 0.
type Rect struct {
	X, Y, Width, Height int
}

// Contains reports whether a mouse event is inside the area.
func (r Rect) Contains(ev MouseEvent) bool {
	x, y := ev.X-1-r.X, ev.Y-1-r.Y
	return x >= 0 && x < r.Width && y >= 0 && y < r.Height
}

// Center returns an area in the middle of the screen, no larger than it.
func Center(width, height, screenWidth, screenHeight int) Rect {
	width, height = min(width, screenWidth), min(height, screenHeight)
	return Rect{X: (screenWidth - width) / 2, Y: (screenHeight - height) / 2, Width: width, Height: height}
}

// Overlay draws lines on top of a frame. Lines that are shorter or longer
// than the area are filled up or cut.
func Overlay(frame, lines []string, area Rect) []string {
	out := append([]string(nil), frame...)
	for len(out) < area.Y+area.Height {
		out = append(out, "")
	}
	for i := range area.Height {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		below := out[area.Y+i]
		right := termtext.Slice(below, area.X+area.Width, math.MaxInt)
		if right != "" {
			// A wide character can start before the edge of the area.
			gap := termtext.Width(below) - area.X - area.Width - termtext.Width(right)
			right = strings.Repeat(" ", max(gap, 0)) + right
		}
		left := termtext.Truncate(below, area.X, "")
		out[area.Y+i] = termtext.Pad(left, area.X) + "\x1b[0m" + termtext.Pad(line, area.Width) + "\x1b[0m" + right
	}
	return out
}

// Box puts lines in a border with a title. The style is an SGR sequence for
// the border. Each line has the given width, including the border.
func Box(lines []string, title string, width int, style string) []string {
	inner := max(width-4, 0)
	edge := func(text string) string { return style + text + "\x1b[0m" }
	if title = termtext.Truncate(title, inner-2, "…"); title != "" {
		title = " " + title + " "
	}
	rule := strings.Repeat("─", max(width-3-termtext.Width(title), 0))
	out := []string{edge("╭─") + title + edge(rule+"╮")}
	for _, line := range lines {
		out = append(out, edge("│")+" "+termtext.Pad(line, inner)+"\x1b[0m "+edge("│"))
	}
	return append(out, edge("╰"+strings.Repeat("─", max(width-2, 0))+"╯"))
}
