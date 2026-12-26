//go:build !darwin && !linux

package pty

import (
	"os"
	"os/exec"
)

// Supported reports whether this platform has a PTY implementation.
const Supported = false

func Open() (*os.File, *os.File, error) { return nil, nil, ErrUnsupported }

func StartWithSize(*exec.Cmd, *Winsize) (*os.File, error) { return nil, ErrUnsupported }

func Setsize(*os.File, *Winsize) error { return ErrUnsupported }

func GetsizeFull(*os.File) (*Winsize, error) { return nil, ErrUnsupported }

func ForegroundProcessGroup(*os.File) (int, error) { return 0, ErrUnsupported }
