//go:build darwin || linux || windows

package pty_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/adrianliechti/go-cli/pty"
	"github.com/adrianliechti/go-cli/tty"
)

// The test binary is also the program in the terminal.
func TestTerminalProgram(t *testing.T) {
	size := func() string {
		s, _ := tty.GetSize(os.Stdout)
		return fmt.Sprintf("%dx%d", s.Width, s.Height)
	}
	switch os.Getenv("GO_CLI_TERMINAL_PROGRAM") {
	case "echo":
		dir, _ := os.Getwd()
		fmt.Printf("size=%s\ndir=%s\n", size(), filepath.Base(dir))
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		// Windows resizes in the background.
		for deadline := time.Now().Add(5 * time.Second); size() != "90x40" && time.Now().Before(deadline); {
			time.Sleep(10 * time.Millisecond)
		}
		fmt.Printf("line=%s,size=%s\n", strings.TrimSpace(line), size())
		os.Exit(7)
	case "flood":
		for {
			fmt.Println(strings.Repeat("flood", 10))
		}
	case "image":
		restore, err := tty.MakeRaw(os.Stdin, os.Stdout)
		if err != nil {
			t.Fatal(err)
		}
		defer restore()
		fmt.Print("\x1b_Ga=T,f=24,s=1,v=1;AAAA\x1b\\end")
	case "stubborn":
		signal.Ignore(syscall.SIGHUP, syscall.SIGTERM)
		fmt.Println("ready")
		time.Sleep(time.Minute)
	}
}

func terminalProgram(name string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestTerminalProgram$")
	cmd.Env = append(os.Environ(), "GO_CLI_TERMINAL_PROGRAM="+name)
	return cmd
}

// screen collects what a terminal shows.
type screen struct {
	mu   sync.Mutex
	text strings.Builder
	end  chan error
}

func (s *screen) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.text.Write(p)
}

func (s *screen) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.text.String()
}

func (s *screen) await(t *testing.T, text string) {
	t.Helper()
	eventually(t, func() bool { return strings.Contains(s.String(), text) }, func() string {
		return fmt.Sprintf("no %q in %q", text, s)
	})
}

func eventually(t *testing.T, done func() bool, message func() string) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !done(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal(message())
		}
	}
}

func startTerminal(t *testing.T, cmd *exec.Cmd) (*pty.Terminal, *screen) {
	t.Helper()
	term, err := pty.StartTerminal(cmd, pty.Winsize{Cols: 120, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { term.Close() })
	s := &screen{end: make(chan error, 1)}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := term.Read(buf)
			s.Write(buf[:n])
			// Newer consoles wait for the terminal to tell what it can do.
			if strings.Contains(string(buf[:n]), "\x1b[c") {
				io.WriteString(term, "\x1b[?62;22c")
			}
			if err == io.EOF {
				err = nil
			}
			if err != nil || n == 0 {
				s.end <- err
				return
			}
		}
	}()
	return term, s
}

// within fails instead of blocking the test.
func within(t *testing.T, limit time.Duration, what string, fn func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- fn() }()
	select {
	case err := <-done:
		return err
	case <-time.After(limit):
		t.Fatalf("%s did not return", what)
		return nil
	}
}

func TestTerminal(t *testing.T) {
	cmd := terminalProgram("echo")
	cmd.Dir = filepath.Join(t.TempDir(), "a folder")
	if err := os.Mkdir(cmd.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	term, screen := startTerminal(t, cmd)
	screen.await(t, "size=120x24")
	screen.await(t, "dir=a folder")
	if err := term.Resize(pty.Winsize{Cols: 90, Rows: 40}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(term, "hello\r"); err != nil {
		t.Fatal(err)
	}
	var exit *exec.ExitError
	for range 2 {
		if err := within(t, 20*time.Second, "Wait", term.Wait); !errors.As(err, &exit) || exit.ExitCode() != 7 {
			t.Fatalf("Wait() = %v, want exit code 7", err)
		}
	}
	if err := within(t, 20*time.Second, "Read", func() error { return <-screen.end }); err != nil {
		t.Errorf("the output ended with %v", err)
	}
	screen.await(t, "line=hello,size=90x40")
	if pid := term.Foreground(); pid != 0 {
		t.Errorf("program %d after the end", pid)
	}

	if err := term.Close(); err != nil {
		t.Errorf("Close() = %v", err)
	}
	if err := term.Resize(pty.Winsize{Cols: 80, Rows: 24}); !errors.Is(err, os.ErrClosed) {
		t.Errorf("Resize() after Close() = %v", err)
	}
	if _, err := term.Write([]byte("x")); !errors.Is(err, os.ErrClosed) {
		t.Errorf("Write() after Close() = %v", err)
	}
}

func TestTerminalClose(t *testing.T) {
	t.Run("unread output", func(t *testing.T) {
		term, err := pty.StartTerminal(terminalProgram("flood"), pty.Winsize{Cols: 80, Rows: 24})
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond) // for the program to wait for a reader
		within(t, 10*time.Second, "Close", term.Close)
		if err := within(t, 10*time.Second, "Wait", term.Wait); err == nil {
			t.Error("the program ended by itself")
		}
	})
	t.Run("program that stays", func(t *testing.T) {
		term, screen := startTerminal(t, terminalProgram("stubborn"))
		screen.await(t, "ready")
		within(t, 10*time.Second, "Close", term.Close)
		if err := within(t, 10*time.Second, "Wait", term.Wait); err == nil {
			t.Error("the program ended by itself")
		}
		within(t, 10*time.Second, "Read", func() error { <-screen.end; return nil })
	})
	t.Run("twice", func(t *testing.T) {
		term, _ := startTerminal(t, terminalProgram("stubborn"))
		for range 2 {
			if err := within(t, 10*time.Second, "Close", term.Close); err != nil {
				t.Errorf("Close() = %v", err)
			}
		}
	})
}

// TestConsole runs what depends on the console once more with the one that
// Microsoft publishes for programs to bring along.
func TestConsole(t *testing.T) {
	if err := pty.LoadConsole(filepath.Join(t.TempDir(), "missing.dll")); err == nil {
		t.Error("loaded a missing file")
	}
	path := os.Getenv("TEST_CONPTY")
	if path == "" {
		t.Skip("needs TEST_CONPTY")
	}
	if err := pty.LoadConsole(path); err != nil {
		t.Fatal(err)
	}
	t.Run("program", TestTerminal)
	t.Run("close", TestTerminalClose)
	t.Run("foreground", TestTerminalForeground)
	t.Run("missing", TestTerminalRefusesCommand)
	term, screen := startTerminal(t, terminalProgram("image"))
	screen.await(t, "end")
	if image := "\x1b_Ga=T,f=24,s=1,v=1;AAAA\x1b\\"; !strings.Contains(screen.String(), image) {
		t.Errorf("the image does not get through: %q", screen)
	}
	if err := within(t, 20*time.Second, "Wait", term.Wait); err != nil {
		t.Error(err)
	}
}

func TestTerminalForeground(t *testing.T) {
	shell, command := exec.Command("/bin/sh"), "sleep 30\r"
	if runtime.GOOS == "windows" {
		shell, command = exec.Command("cmd.exe"), "ping -n 30 127.0.0.1\r"
	}
	shell.Env = append(os.Environ(), "PS1=ready>", "PROMPT=ready$G", "ENV=")
	term, screen := startTerminal(t, shell)
	screen.await(t, "ready>")
	eventually(t, func() bool { return term.Foreground() == 0 }, func() string { return "a program at the prompt" })
	if _, err := io.WriteString(term, command); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return term.Foreground() > 0 }, func() string { return "no program: " + screen.String() })
}

func TestTerminalRefusesCommand(t *testing.T) {
	for name, change := range map[string]func(*exec.Cmd) *exec.Cmd{
		"stream":  func(cmd *exec.Cmd) *exec.Cmd { cmd.Stderr = io.Discard; return cmd },
		"context": func(cmd *exec.Cmd) *exec.Cmd { return exec.CommandContext(context.Background(), cmd.Path) },
		"missing": func(*exec.Cmd) *exec.Cmd { return exec.Command(filepath.Join(t.TempDir(), "missing")) },
		"unknown": func(*exec.Cmd) *exec.Cmd { return exec.Command("go-cli-missing") },
		"folder":  func(cmd *exec.Cmd) *exec.Cmd { cmd.Dir = filepath.Join(t.TempDir(), "missing"); return cmd },
		"nothing": func(*exec.Cmd) *exec.Cmd { return &exec.Cmd{} },
	} {
		t.Run(name, func(t *testing.T) {
			cmd := change(terminalProgram(""))
			term, err := pty.StartTerminal(cmd, pty.Winsize{Cols: 80, Rows: 24})
			if term != nil || err == nil || cmd.Process != nil {
				t.Fatalf("StartTerminal() = %v, %v", term, err)
			}
		})
	}
}
