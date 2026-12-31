//go:build darwin || linux

package pty

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/adrianliechti/go-cli/internal/termfd"
)

// Supported reports whether this platform has terminals for programs.
const Supported = true

// StartWithSize is like [Start] but applies size, if supplied, before the
// child runs. The terminal is attached to each unset standard stream.
// It takes over session, process group and controlling terminal settings
// while preserving other options in cmd.SysProcAttr.
func StartWithSize(cmd *exec.Cmd, size *Winsize) (*os.File, error) {
	if cmd == nil {
		return nil, os.ErrInvalid
	}
	var attrs syscall.SysProcAttr
	if cmd.SysProcAttr != nil {
		attrs = *cmd.SysProcAttr
	}
	// A new session already creates a process group led by the child.
	attrs.Setsid, attrs.Setctty = true, true
	attrs.Setpgid, attrs.Foreground, attrs.Noctty = false, false, false
	switch {
	case cmd.Stdin == nil:
		attrs.Ctty = 0
	case cmd.Stdout == nil:
		attrs.Ctty = 1
	default:
		attrs.Ctty = 2
	}
	return StartWithAttrs(cmd, size, &attrs)
}

// Setsize changes the terminal's window size.
func Setsize(t *os.File, size *Winsize) error {
	if size == nil {
		return os.ErrInvalid
	}
	ws := unix.Winsize{Row: size.Rows, Col: size.Cols, Xpixel: size.X, Ypixel: size.Y}
	return termfd.Control(t, func(fd int) error {
		return unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, &ws)
	})
}

// GetsizeFull returns the terminal's size in cells and pixels.
func GetsizeFull(t *os.File) (*Winsize, error) {
	var ws *unix.Winsize
	err := termfd.Control(t, func(fd int) error {
		var err error
		ws, err = unix.IoctlGetWinsize(fd, unix.TIOCGWINSZ)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &Winsize{Rows: ws.Row, Cols: ws.Col, X: ws.Xpixel, Y: ws.Ypixel}, nil
}

// ForegroundProcessGroup returns the process group ID in the foreground of t.
func ForegroundProcessGroup(t *os.File) (int, error) {
	var group int
	err := termfd.Control(t, func(fd int) error {
		var err error
		group, err = foregroundGroup(fd)
		return err
	})
	return group, err
}
