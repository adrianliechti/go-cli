//go:build darwin || linux

package pty_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/adrianliechti/go-cli/pty"
)

func openPair(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	master, tty, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		master.Close()
		tty.Close()
	})
	return master, tty
}

func TestWindowSize(t *testing.T) {
	master, tty := openPair(t)
	other, otherTTY := openPair(t)
	want := pty.Winsize{Rows: 42, Cols: 123, X: 984, Y: 672}
	if err := pty.Setsize(master, &want); err != nil {
		t.Fatal(err)
	}
	if err := pty.InheritSize(tty, other); err != nil {
		t.Fatal(err)
	}
	got, err := pty.GetsizeFull(otherTTY)
	if err != nil || *got != want {
		t.Fatalf("inherited size = %+v, %v, want %+v", got, err, want)
	}
	if err := pty.Setsize(master, nil); !errors.Is(err, os.ErrInvalid) {
		t.Errorf("nil window size: %v", err)
	}
	if err := master.Close(); err != nil {
		t.Fatal(err)
	}
	if err := pty.Setsize(master, &want); !errors.Is(err, os.ErrClosed) {
		t.Errorf("resize after close: %v", err)
	}
	if _, _, err := pty.Getsize(master); !errors.Is(err, os.ErrClosed) {
		t.Errorf("get size after close: %v", err)
	}
}

func TestMasterDeadlineAndClose(t *testing.T) {
	master, _ := openPair(t)
	if err := master.SetReadDeadline(time.Now().Add(10 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	var buf [1]byte
	if _, err := master.Read(buf[:]); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("read past deadline: %v", err)
	}
	if err := master.SetReadDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	read := make(chan error, 1)
	ready := make(chan struct{})
	go func() {
		close(ready)
		_, err := master.Read(buf[:])
		read <- err
	}()
	<-ready
	if err := pty.Setsize(master, &pty.Winsize{Rows: 25, Cols: 80}); err != nil {
		t.Fatal(err)
	}
	// The terminal end stays open. Closing the master alone must wake Read.
	if err := master.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-read:
		if !errors.Is(err, os.ErrClosed) {
			t.Fatalf("read on close: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close left Read blocked")
	}
}

// Use the test binary as the child so these tests need no shell or stty.
func TestTerminalChild(t *testing.T) {
	switch os.Getenv("GO_CLI_PTY_CHILD") {
	case "echo":
		rows, cols, err := pty.Getsize(os.Stdin)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Println(rows, cols)
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		rows, cols, err = pty.Getsize(os.Stderr)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(os.Stderr, "received %q at %dx%d\n", line, rows, cols)
		os.Exit(7)
	case "redirect":
		fmt.Fprint(os.Stderr, "redirected")
		io.Copy(os.Stdout, os.Stdin)
	}
}

func child(t *testing.T, mode string) *exec.Cmd {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestTerminalChild$")
	cmd.Env = append(os.Environ(), "GO_CLI_PTY_CHILD="+mode)
	return cmd
}

func TestStartWithSize(t *testing.T) {
	cmd := child(t, "echo")
	attrs := &syscall.SysProcAttr{Setpgid: true}
	cmd.SysProcAttr = attrs
	master, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 24, Cols: 120})
	if err != nil {
		t.Fatal(err)
	}
	defer master.Close()
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	if !attrs.Setpgid || attrs.Setsid {
		t.Fatal("modified caller's process attributes")
	}
	if err := master.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(master)
	line, err := reader.ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "24 120" {
		t.Fatalf("initial size = %q, %v", line, err)
	}
	if id, err := pty.ForegroundProcessGroup(master); err != nil || id != cmd.Process.Pid {
		t.Fatalf("foreground = %d, %v, want %d", id, err, cmd.Process.Pid)
	}
	if err := pty.Setsize(master, &pty.Winsize{Rows: 40, Cols: 90}); err != nil {
		t.Fatal(err)
	}
	// Backspace in canonical mode should erase all three bytes of 明.
	if _, err := io.WriteString(master, "小明\x7f\n"); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(reader)
	// Linux reports EIO after the last copy of the tty closes.
	if err != nil && !errors.Is(err, syscall.EIO) {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte(`received "小\n" at 40x90`)) {
		t.Errorf("output after resize = %q", out)
	}
	if err := cmd.Wait(); err == nil || cmd.ProcessState.ExitCode() != 7 {
		t.Fatalf("expected exit status 7, got %v", err)
	}
}

func TestStartRedirectedStreams(t *testing.T) {
	cmd := child(t, "redirect")
	var stderr bytes.Buffer
	cmd.Stdin = strings.NewReader("from pipe")
	cmd.Stderr = &stderr
	master, err := pty.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer master.Close()
	out, readErr := io.ReadAll(master)
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out, []byte("from pipe")) || stderr.String() != "redirected" {
		t.Fatalf("output = %q, stderr = %q, read error = %v", out, &stderr, readErr)
	}
}

func TestStartFailure(t *testing.T) {
	cmd := exec.Command(t.TempDir() + "/missing")
	master, err := pty.Start(cmd)
	if master != nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing command: %v, %v", master, err)
	}
	if cmd.Stdin != nil || cmd.Stdout != nil || cmd.Stderr != nil || cmd.SysProcAttr != nil {
		t.Fatal("failed start left command pointing to a closed terminal")
	}
}

func TestStartWithoutTerminalStream(t *testing.T) {
	cmd := child(t, "redirect")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(""), io.Discard, io.Discard
	master, err := pty.Start(cmd)
	if master != nil || err == nil || cmd.Process != nil {
		t.Fatal("started a child with no stream connected to the terminal")
	}
}
