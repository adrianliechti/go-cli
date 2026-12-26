package pty

import (
	"unsafe"

	"golang.org/x/sys/unix"
)

const getTermios, setTermios = unix.TIOCGETA, unix.TIOCSETA

func openTTY(master int) (int, string, error) {
	if err := unix.IoctlSetInt(master, unix.TIOCPTYGRANT, 0); err != nil {
		return -1, "", err
	}
	if err := unix.IoctlSetInt(master, unix.TIOCPTYUNLK, 0); err != nil {
		return -1, "", err
	}

	// TIOCPTYGNAME writes a 128-byte pathname. Keep the pointer conversion
	// in the syscall itself so the buffer stays pinned until it returns.
	var buf [128]byte
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(master), unix.TIOCPTYGNAME, uintptr(unsafe.Pointer(&buf[0])))
	if errno != 0 {
		return -1, "", errno
	}
	name := unix.ByteSliceToString(buf[:])
	fd, err := unix.Open(name, ttyFlags, 0)
	return fd, name, err
}

func foregroundGroup(fd int) (int, error) {
	return unix.IoctlGetInt(fd, unix.TIOCGPGRP)
}
