//go:build !darwin && !linux && !windows

package pty

import (
	"os"
	"os/exec"
)

// Supported reports whether this platform has terminals for programs.
const Supported = false

// LoadConsole is for Windows only.
func LoadConsole(string) error { return ErrUnsupported }

type device struct{}

func startDevice(*exec.Cmd, Winsize) (*device, error) { return nil, ErrUnsupported }

func (*device) read([]byte) (int, error)                 { return 0, ErrUnsupported }
func (*device) write([]byte) (int, error)                { return 0, ErrUnsupported }
func (*device) resize(Winsize) error                     { return ErrUnsupported }
func (*device) foreground(int) int                       { return 0 }
func (*device) ended()                                   {}
func (*device) close(*os.Process, <-chan struct{}) error { return ErrUnsupported }
