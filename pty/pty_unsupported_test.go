//go:build !darwin && !linux

package pty_test

import (
	"os/exec"
	"testing"

	"github.com/adrianliechti/go-cli/pty"
)

func TestUnsupported(t *testing.T) {
	if pty.Supported {
		t.Error("reported PTY support")
	}
	if m, tty, err := pty.Open(); m != nil || tty != nil || err != pty.ErrUnsupported {
		t.Errorf("Open() = %v, %v, %v", m, tty, err)
	}
	cmd := &exec.Cmd{}
	if m, err := pty.Start(cmd); m != nil || err != pty.ErrUnsupported || cmd.Process != nil {
		t.Errorf("Start() = %v, %v", m, err)
	}
	if err := pty.Setsize(nil, nil); err != pty.ErrUnsupported {
		t.Errorf("Setsize() = %v", err)
	}
}
