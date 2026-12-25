package cli

import (
	"fmt"
	"time"
)

// Spinner frames (braille dots)
var spinnerFrames = []rune{'⠋', '⠙', '⠹', '⠸', '⠼', '⠴', '⠦', '⠧', '⠇', '⠏'}

func Run(title string, fn func() error) error {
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
			if err != nil {
				fmt.Println(markFail() + " " + themeText(title))
			} else {
				fmt.Println(markDone() + " " + themeText(title))
			}
			return err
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
