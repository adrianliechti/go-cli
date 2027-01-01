package cli

import (
	"fmt"
	"os"
	"time"
)

// Spinner frames (braille dots)
var spinnerFrames = []rune{'⠋', '⠙', '⠹', '⠸', '⠼', '⠴', '⠦', '⠧', '⠇', '⠏'}

// Run shows a spinner while fn is running, and then whether it has failed. If
// standard output is redirected, it only does the latter.
func Run(title string, fn func() error) error {
	finish := func(err error) error {
		mark := markDone()
		if err != nil {
			mark = markFail()
		}
		printLine(os.Stdout, mark+" "+themeText(title))
		return err
	}

	if !IsTerminal() {
		return finish(fn())
	}

	done := make(chan error, 1)
	go func() { done <- fn() }()

	// Hide cursor
	hideCursor()
	defer showCursor()

	// Spinner loop
	frame := 0
	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case err := <-done:
			clearLine()
			return finish(err)
		case <-ticker.C:
			clearLine()
			spinner := themeHighlight(string(spinnerFrames[frame]))
			fmt.Print(spinner + " " + themeText(title))
			frame = (frame + 1) % len(spinnerFrames)
		}
	}
}

func MustRun(title string, fn func() error) error {
	err := Run(title, fn)

	if err != nil {
		Fatal(err)
	}

	return err
}
