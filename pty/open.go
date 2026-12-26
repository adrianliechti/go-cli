//go:build darwin || linux

package pty

import (
	"os"

	"golang.org/x/sys/unix"
)

const ttyFlags = unix.O_RDWR | unix.O_NOCTTY | unix.O_CLOEXEC

// Open returns the master and terminal ends of a new pseudo-terminal.
// The caller owns both files.
func Open() (master, tty *os.File, err error) {
	// Make only the master pollable so a deadline or Close interrupts Read.
	// Programs using the terminal end expect blocking standard streams.
	m, err := unix.Open("/dev/ptmx", ttyFlags|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, &os.PathError{Op: "open", Path: "/dev/ptmx", Err: err}
	}
	s, name, err := openTTY(m)
	if err != nil {
		unix.Close(m)
		return nil, nil, os.NewSyscallError("open tty", err)
	}

	// In canonical mode, erase a whole UTF-8 character on Backspace.
	settings, err := unix.IoctlGetTermios(s, getTermios)
	if err == nil && settings.Iflag&unix.IUTF8 == 0 {
		settings.Iflag |= unix.IUTF8
		err = unix.IoctlSetTermios(s, setTermios, settings)
	}
	if err != nil {
		unix.Close(s)
		unix.Close(m)
		return nil, nil, os.NewSyscallError("termios", err)
	}
	return os.NewFile(uintptr(m), "/dev/ptmx"), os.NewFile(uintptr(s), name), nil
}
