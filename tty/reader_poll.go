//go:build aix || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package tty

import (
	"time"

	"golang.org/x/sys/unix"
)

func poll(file, pipe int, d time.Duration) (ready, canceled bool, err error) {
	timeout := -1
	if d >= 0 {
		timeout = int((d + time.Millisecond - 1) / time.Millisecond)
	}
	fds := []unix.PollFd{{Fd: int32(file), Events: unix.POLLIN}, {Fd: int32(pipe), Events: unix.POLLIN}}
	_, err = unix.Poll(fds, timeout)
	return fds[0].Revents != 0, fds[1].Revents != 0, err
}
