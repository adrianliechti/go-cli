// Package ansi builds the escape sequences for colors, styles and links.
package ansi

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/adrianliechti/go-cli/termtext"
)

// Color is a 24-bit color.
type Color struct {
	R, G, B uint8
}

// Hex parses "#rrggbb". Invalid input gives black.
func Hex(s string) Color {
	s = strings.TrimPrefix(s, "#")
	n, err := strconv.ParseUint(s, 16, 24)
	if err != nil || len(s) != 6 {
		return Color{}
	}
	return Color{uint8(n >> 16), uint8(n >> 8), uint8(n)}
}

// String returns the color as "#rrggbb".
func (c Color) String() string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

const (
	Reset     = "\x1b[0m"
	Bold      = "\x1b[1m"
	Dim       = "\x1b[2m"
	Italic    = "\x1b[3m"
	Underline = "\x1b[4m"
	Reverse   = "\x1b[7m"
	Strike    = "\x1b[9m"
)

// Terminals without 24-bit color get the closest entry of their palette.
var trueColor = os.Getenv("TERM") == "" ||
	strings.Contains(os.Getenv("COLORTERM"), "truecolor") || strings.Contains(os.Getenv("COLORTERM"), "24bit")

// Fg returns the sequence that sets the text color.
func Fg(c Color) string { return sequence(38, c) }

// Bg returns the sequence that sets the background color.
func Bg(c Color) string { return sequence(48, c) }

func sequence(target int, c Color) string {
	if trueColor {
		return fmt.Sprintf("\x1b[%d;2;%d;%d;%dm", target, c.R, c.G, c.B)
	}
	return fmt.Sprintf("\x1b[%d;5;%dm", target, to256(int(c.R), int(c.G), int(c.B)))
}

// Hyperlink links text without showing the destination. Destinations that a
// terminal cannot open leave the text as it is.
func Hyperlink(text, destination string) string {
	if !termtext.ValidHyperlink(destination) {
		return text
	}
	return "\x1b]8;;" + destination + "\x1b\\" + text + "\x1b]8;;\x1b\\"
}

// to256 maps RGB to the xterm palette, preferring the 24-step gray ramp for
// near-neutral colors and the 6x6x6 cube otherwise.
func to256(r, g, b int) int {
	maxC := max(r, max(g, b))
	minC := min(r, min(g, b))

	if maxC-minC < 24 {
		avg := (r + g + b) / 3
		if avg < 4 {
			return 16
		}
		if avg > 246 {
			return 231
		}
		return 232 + min(23, (avg-8)/10)
	}

	step := func(v int) int {
		if v < 48 {
			return 0
		}
		if v < 115 {
			return 1
		}
		return min(5, (v-35)/40)
	}

	return 16 + 36*step(r) + 6*step(g) + step(b)
}

// Blend mixes fg into bg. An alpha of 0 gives bg and 1 gives fg.
func Blend(fg, bg Color, alpha float64) Color {
	mix := func(f, b uint8) uint8 {
		return uint8(float64(b) + (float64(f)-float64(b))*alpha)
	}

	return Color{R: mix(fg.R, bg.R), G: mix(fg.G, bg.G), B: mix(fg.B, bg.B)}
}
