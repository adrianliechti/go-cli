package tty

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// IsLight reports whether the terminal has a light background, for a program
// to choose its colors. It asks the terminal, which has 200 milliseconds to
// answer, and goes by the variable COLORFGBG if it does not. A background that
// stays unknown is dark. Call it before anything else reads in.
//
// It does not ask on Windows.
func IsLight(in, out *os.File) bool {
	return isLight(os.Getenv("COLORFGBG"), func() (light, known bool) {
		return queryBackground(in, out, 200*time.Millisecond)
	})
}

func isLight(colorFGBG string, query func() (light, known bool)) bool {
	// The variable can be out of date, as it stays the same when the colors of
	// a window change.
	if light, known := query(); known {
		return light
	}
	parts := strings.Split(colorFGBG, ";")
	bg := parts[len(parts)-1]
	return len(parts) >= 2 && (bg == "7" || bg == "15")
}

// parseBackground reads the answer to OSC 11. One that is not complete yet
// must not count, as it could be another color.
func parseBackground(s string) (light, ok bool) {
	_, s, found := strings.Cut(s, "\x1b]11;rgb:")
	end := strings.IndexAny(s, "\a\x1b")
	if !found || end < 0 || s[end] == '\x1b' && !strings.HasPrefix(s[end:], "\x1b\\") {
		return false, false
	}
	parts := strings.Split(s[:end], "/")
	if len(parts) != 3 {
		return false, false
	}
	var luma float64
	for i, weight := range []float64{0.299, 0.587, 0.114} {
		value, err := strconv.ParseUint(parts[i], 16, 16)
		if err != nil || len(parts[i]) > 4 {
			return false, false
		}
		luma += weight * float64(value) / float64(uint(1)<<(4*len(parts[i]))-1)
	}
	return luma > 0.5, true
}
