//go:build darwin || linux

package pty

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// LoadConsole is for Windows only.
func LoadConsole(string) error { return ErrUnsupported }

type device struct{ master *os.File }

func startDevice(cmd *exec.Cmd, size Winsize) (*device, error) {
	master, err := StartWithSize(cmd, &size)
	if err != nil {
		return nil, err
	}
	return &device{master}, nil
}

func (d *device) read(p []byte) (int, error) {
	n, err := d.master.Read(p)
	if errors.Is(err, syscall.EIO) {
		err = io.EOF // Linux reports it like this.
	}
	return n, err
}

func (d *device) write(p []byte) (int, error) { return d.master.Write(p) }

func (d *device) resize(size Winsize) error { return Setsize(d.master, &size) }

func (d *device) foreground(shell int) int {
	group, err := ForegroundProcessGroup(d.master)
	if err != nil || group == shell {
		return 0
	}
	return group
}

func (d *device) ended() {}

func (d *device) close(process *os.Process, exited <-chan struct{}) error {
	select {
	case <-exited:
		return d.master.Close()
	default:
	}
	waitForJobExec(process.Pid)
	// A shell passes SIGHUP on to its jobs, which are in other process groups.
	// SIGKILL would leave them running.
	_ = syscall.Kill(-process.Pid, syscall.SIGHUP)
	// One that is stopped would not notice.
	_ = syscall.Kill(-process.Pid, syscall.SIGCONT)
	select {
	case <-exited:
	case <-time.After(grace):
		_ = syscall.Kill(-process.Pid, syscall.SIGKILL)
	}
	return d.master.Close()
}
