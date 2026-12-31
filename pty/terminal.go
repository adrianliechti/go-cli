package pty

import (
	"errors"
	"os/exec"
	"sync"
	"time"
)

// Terminal is a program in a terminal of its own. It works the same on Linux,
// macOS and Windows, where it is a pseudo console (ConPTY).
type Terminal struct {
	cmd    *exec.Cmd
	device *device
	exited chan struct{}
	err    error // of the program once it exited
	close  func() error
}

// grace is how long a program has to end after its terminal closed.
const grace = 2 * time.Second

// StartTerminal runs cmd in a new terminal, which is all of its standard
// streams. The caller must close the terminal, and use its Wait method in
// place of the one of cmd. Close also takes the place of a context.
func StartTerminal(cmd *exec.Cmd, size Winsize) (*Terminal, error) {
	switch {
	case cmd.Process != nil:
		return nil, errors.New("pty: the command has already started")
	case cmd.Stdin != nil || cmd.Stdout != nil || cmd.Stderr != nil:
		return nil, errors.New("pty: the command has streams besides the terminal")
	case cmd.Cancel != nil:
		return nil, errors.New("pty: the command has a context; close the terminal instead")
	}
	d, err := startDevice(cmd, size)
	if err != nil {
		return nil, err
	}
	t := &Terminal{cmd: cmd, device: d, exited: make(chan struct{})}
	t.close = sync.OnceValue(func() error { return d.close(cmd.Process, t.exited) })
	go func() {
		t.err = cmd.Wait()
		close(t.exited)
		d.ended()
	}()
	return t, nil
}

// Read returns output of the program, and io.EOF after the last of it.
func (t *Terminal) Read(p []byte) (int, error) { return t.device.read(p) }

// Write sends input to the program. The Enter key is "\r".
func (t *Terminal) Write(p []byte) (int, error) { return t.device.write(p) }

// Resize changes the size. Windows has none in pixels.
func (t *Terminal) Resize(size Winsize) error { return t.device.resize(size) }

// Foreground returns the ID of the process that the program, a shell, runs
// right now. It is 0 while the shell waits at its prompt.
func (t *Terminal) Foreground() int {
	select {
	case <-t.exited:
		return 0
	default:
		return t.device.foreground(t.cmd.Process.Pid)
	}
}

// Wait returns the result of the program once it ended, as [exec.Cmd.Wait]
// does. It may be called more than once, and before the output is read.
func (t *Terminal) Wait() error {
	<-t.exited
	return t.err
}

// Close hangs up and drops output that is not read yet. It kills a program
// that does not end then.
func (t *Terminal) Close() error { return t.close() }
