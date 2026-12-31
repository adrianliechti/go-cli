//go:build !darwin && !linux && !windows

package pty

import (
	"os"
	"os/exec"
)

// Supported reports whether this platform has terminals for programs.
const Supported = false

type device struct{}

func startDevice(*exec.Cmd, Winsize) (*device, error) { return nil, ErrUnsupported }

func (*device) read([]byte) (int, error)                 { return 0, ErrUnsupported }
func (*device) write([]byte) (int, error)                { return 0, ErrUnsupported }
func (*device) resize(Winsize) error                     { return ErrUnsupported }
func (*device) busy(int) bool                            { return false }
func (*device) ended()                                   {}
func (*device) close(*os.Process, <-chan struct{}) error { return ErrUnsupported }
