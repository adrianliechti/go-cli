//go:build unix

package tty

import (
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/adrianliechti/go-cli/internal/termfd"
)

func queryBackground(in, out *os.File, timeout time.Duration) (light, known bool) {
	if !IsTerminal(in) || !IsTerminal(out) {
		return false, false
	}
	restore, err := MakeRaw(in, nil)
	if err != nil {
		return false, false
	}
	defer restore()
	if _, err := io.WriteString(out, "\x1b]11;?\a"); err != nil {
		return false, false
	}
	_ = termfd.Control(in, func(fd int) error {
		light, known = readBackground(fd, timeout)
		return nil
	})
	return light, known
}

// readBackground waits with poll, as a terminal can refuse a deadline and a
// read that is still waiting would take away the next key.
func readBackground(fd int, timeout time.Duration) (light, known bool) {
	deadline := time.Now().Add(timeout)
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	var answer strings.Builder
	var buf [128]byte
	for answer.Len() < 4096 {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			break
		}
		n, err := unix.Poll(fds, int((remaining+time.Millisecond-1)/time.Millisecond))
		if err == unix.EINTR {
			continue
		}
		if err != nil || n == 0 || fds[0].Revents&unix.POLLIN == 0 {
			break
		}
		n, err = unix.Read(fd, buf[:])
		if err == unix.EINTR || err == unix.EAGAIN {
			continue
		}
		if err != nil || n == 0 {
			break
		}
		answer.Write(buf[:n])
		if light, ok := parseBackground(answer.String()); ok {
			return light, true
		}
	}
	return false, false
}
