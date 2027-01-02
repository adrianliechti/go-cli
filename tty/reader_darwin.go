package tty

import (
	"time"

	"golang.org/x/sys/unix"
)

// On macOS, poll does not support every terminal device.
func poll(file, pipe int, d time.Duration) (ready, canceled bool, err error) {
	if max(file, pipe) >= unix.FD_SETSIZE {
		return false, false, unix.EMFILE
	}
	var fds unix.FdSet
	fds.Set(file)
	fds.Set(pipe)
	var timeout *unix.Timeval
	if d >= 0 {
		t := unix.NsecToTimeval(int64(d))
		timeout = &t
	}
	n, err := unix.Select(max(file, pipe)+1, &fds, nil, nil, timeout)
	if err != nil || n == 0 {
		return false, false, err
	}
	return fds.IsSet(file), fds.IsSet(pipe), nil
}
