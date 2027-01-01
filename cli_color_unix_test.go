//go:build darwin || linux

package cli_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/adrianliechti/go-cli/pty"
)

// As in "app | grep", whose messages are still in a terminal.
func TestColorOneRedirected(t *testing.T) {
	master, slave, err := pty.Open()
	if err != nil {
		t.Skip(err)
	}
	defer master.Close()
	defer slave.Close()

	var stdout bytes.Buffer
	cmd := colorProgram()
	cmd.Stdout, cmd.Stderr = &stdout, slave
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	slave.Close()

	// Linux reports an error at the end rather than EOF.
	stderr, _ := io.ReadAll(master)
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if got := stdout.String(); got != plainOut {
		t.Errorf("stdout = %q, want %q", got, plainOut)
	}
	if got := strings.Count(string(stderr), "\x1b[38;"); got != 5 {
		t.Errorf("stderr has %d colors, want 5: %q", got, stderr)
	}
}
