package tty

import (
	"os"

	"golang.org/x/sys/windows"

	"github.com/adrianliechti/go-cli/internal/termfd"
)

func setupOutput(out *os.File) (func() error, error) {
	if !IsTerminal(out) {
		return nil, nil
	}
	var saved uint32
	err := termfd.Control(out, func(fd int) error {
		h := windows.Handle(fd)
		if err := windows.GetConsoleMode(h, &saved); err != nil {
			return err
		}
		return windows.SetConsoleMode(h, saved|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING|windows.DISABLE_NEWLINE_AUTO_RETURN)
	})
	if err != nil {
		return nil, err
	}
	return func() error {
		return termfd.Control(out, func(fd int) error {
			return windows.SetConsoleMode(windows.Handle(fd), saved)
		})
	}, nil
}
