package pty

import (
	"strconv"

	"golang.org/x/sys/unix"
)

const getTermios, setTermios = unix.TCGETS, unix.TCSETS

func openTTY(master int) (int, string, error) {
	if err := unix.IoctlSetPointerInt(master, unix.TIOCSPTLCK, 0); err != nil {
		return -1, "", err
	}
	n, err := unix.IoctlGetUint32(master, unix.TIOCGPTN)
	if err != nil {
		return -1, "", err
	}
	name := "/dev/pts/" + strconv.FormatUint(uint64(n), 10)

	// Ask the kernel for the peer directly. The caller's /dev/pts may
	// belong to a different mount namespace. Older kernels need the path.
	fd, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(master), unix.TIOCGPTPEER, ttyFlags)
	switch errno {
	case 0:
		return int(fd), name, nil
	case unix.ENOTTY, unix.EINVAL:
		s, err := unix.Open(name, ttyFlags, 0)
		return s, name, err
	default:
		return -1, "", errno
	}
}

func foregroundGroup(fd int) (int, error) {
	group, err := unix.IoctlGetUint32(fd, unix.TIOCGPGRP)
	return int(int32(group)), err
}
