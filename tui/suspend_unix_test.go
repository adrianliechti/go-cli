//go:build darwin || linux

package tui

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/adrianliechti/go-cli/pty"
)

// The test binary is also the program that the shell runs.
func TestSuspendProgram(t *testing.T) {
	if os.Getenv("GO_CLI_SUSPEND_PROGRAM") == "" {
		return
	}
	term := NewTerminal()
	if err := term.Start(); err != nil {
		t.Fatal(err)
	}
	defer term.Stop()
	term.SetTitle("program")
	term.EnableMouse(true)
	resumed := 0
	for {
		width, height := term.Size()
		term.Render([]string{fmt.Sprintf("resumed=%d size=%dx%d", resumed, width, height)}, nil)
		switch ev := (<-term.Events()).(type) {
		case ResizeEvent:
			term.Resized(ev.Width, ev.Height)
		case KeyEvent:
			if ev.Key == KeyCtrl && ev.Rune == 'z' {
				if err := term.Suspend(); err != nil {
					t.Fatal(err)
				}
				resumed++
			} else if ev.Rune == 'q' {
				return
			}
		}
	}
}

// output returns functions that wait for the next text and send input.
func output(t *testing.T, cmd *exec.Cmd) (term *pty.Terminal, wait func(string) string, send func(string)) {
	t.Helper()
	cmd.Env = append(os.Environ(), "GO_CLI_SUSPEND_PROGRAM=1", "PS1=ready>", "ENV=", "BASH_SILENCE_DEPRECATION_WARNING=1")
	term, err := pty.StartTerminal(cmd, pty.Winsize{Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { term.Close() })
	chunks := make(chan []byte, 1024)
	go func() {
		defer close(chunks)
		for {
			buf := make([]byte, 4096)
			n, err := term.Read(buf)
			chunks <- buf[:n]
			if err != nil {
				return
			}
		}
	}()
	var pending []byte
	wait = func(text string) string {
		t.Helper()
		timeout := time.After(20 * time.Second)
		for {
			if at := bytes.Index(pending, []byte(text)); at >= 0 {
				seen := string(pending[:at+len(text)])
				pending = pending[at+len(text):]
				return seen
			}
			select {
			case chunk, ok := <-chunks:
				if !ok {
					t.Fatalf("ended without %q: %q", text, pending)
				}
				pending = append(pending, chunk...)
			case <-timeout:
				t.Fatalf("no %q in %q", text, pending)
			}
		}
	}
	send = func(text string) {
		t.Helper()
		if _, err := io.WriteString(term, text); err != nil {
			t.Fatal(err)
		}
	}
	return term, wait, send
}

func TestSuspend(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("needs bash")
	}
	term, wait, send := output(t, exec.Command(bash, "--norc", "--noprofile", "-i"))
	wait("ready>")
	send("'" + os.Args[0] + "' -test.run='^TestSuspendProgram$'\r")
	wait("resumed=0 size=80x24")
	for i := range 2 {
		send("\x1a")
		seen := wait("ready>")
		for _, seq := range []string{disableMouse, popKeyboard, leaveScreen, disableReports, resetTitle} {
			if strings.Count(seen, seq) != 1 {
				t.Errorf("%q is not in %q", seq, seen)
			}
		}
		// The shell works as usual, and the window changes meanwhile.
		send("stty -a | grep -c -w -- -icanon; echo raw=$?\r")
		wait("raw=1")
		width := uint16(100 + i)
		if err := term.Resize(pty.Winsize{Cols: width, Rows: 30}); err != nil {
			t.Fatal(err)
		}
		send("fg\r")
		seen = wait(fmt.Sprintf("resumed=%d size=%dx30", i+1, width))
		for _, seq := range []string{enterScreen, pushKeyboard, enableReports, enableMouse, "\x1b]2;program\x1b\\"} {
			if !strings.Contains(seen, seq) {
				t.Errorf("%q is not in %q", seq, seen)
			}
		}
	}
	send("q")
	wait("ready>")
}

func TestSuspendWithoutShell(t *testing.T) {
	_, wait, send := output(t, exec.Command(os.Args[0], "-test.run=^TestSuspendProgram$"))
	wait("resumed=0")
	send("\x1a")
	wait("resumed=1")
	send("q")
	wait(leaveScreen)
}

func TestSuspendVirtualTerminal(t *testing.T) {
	terminal := NewVirtualTerminal(strings.NewReader(""), io.Discard, 80, 24)
	if err := terminal.Suspend(); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Suspend() = %v", err)
	}
}
