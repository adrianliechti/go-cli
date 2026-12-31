// Package pty runs programs in terminals of their own: [StartTerminal] on
// Linux, macOS and Windows. The functions that work with files, [Open], [Start]
// and those for sizes, are for Linux and macOS. They return [ErrUnsupported]
// elsewhere, as a pseudo console of Windows is not a file.
package pty

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// ErrUnsupported is returned for what a platform does not have.
var ErrUnsupported = errors.ErrUnsupported

// Winsize specifies the terminal dimensions in cells and optionally pixels.
type Winsize struct {
	Rows, Cols uint16
	X, Y       uint16
}

// Start runs cmd in a new session with a controlling terminal. The caller
// owns the returned master file and must close it and call cmd.Wait.
func Start(cmd *exec.Cmd) (*os.File, error) {
	return StartWithSize(cmd, nil)
}

// StartWithAttrs is like [StartWithSize] but uses attrs as supplied, in place
// of cmd.SysProcAttr. In particular, nil starts without a new session.
func StartWithAttrs(cmd *exec.Cmd, size *Winsize, attrs *syscall.SysProcAttr) (*os.File, error) {
	if cmd == nil {
		return nil, os.ErrInvalid
	}
	if cmd.Stdin != nil && cmd.Stdout != nil && cmd.Stderr != nil {
		return nil, errors.New("pty: no standard stream available for the terminal")
	}
	master, tty, err := Open()
	if err != nil {
		return nil, err
	}
	defer tty.Close()
	if size != nil {
		if err := Setsize(master, size); err != nil {
			master.Close()
			return nil, err
		}
	}

	// Leave caller-provided streams alone. Remove our references to the
	// parent's copy of the tty once the child has inherited it.
	if cmd.Stdin == nil {
		cmd.Stdin = tty
		defer func() { cmd.Stdin = nil }()
	}
	if cmd.Stdout == nil {
		cmd.Stdout = tty
		defer func() { cmd.Stdout = nil }()
	}
	if cmd.Stderr == nil {
		cmd.Stderr = tty
		defer func() { cmd.Stderr = nil }()
	}
	original := cmd.SysProcAttr
	cmd.SysProcAttr = attrs
	if err := cmd.Start(); err != nil {
		cmd.SysProcAttr = original
		master.Close()
		return nil, err
	}
	return master, nil
}

// Getsize returns the number of rows and columns in the terminal.
func Getsize(t *os.File) (rows, cols int, err error) {
	size, err := GetsizeFull(t)
	if err != nil {
		return 0, 0, err
	}
	return int(size.Rows), int(size.Cols), nil
}

// InheritSize copies the full window size from src to dst.
func InheritSize(src, dst *os.File) error {
	size, err := GetsizeFull(src)
	if err != nil {
		return err
	}
	return Setsize(dst, size)
}
