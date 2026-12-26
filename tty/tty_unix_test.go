//go:build darwin || linux

package tty_test

import (
	"context"
	"errors"
	"os"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/adrianliechti/go-cli/pty"
	"github.com/adrianliechti/go-cli/tty"
)

func terminal(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		slave.Close()
		master.Close()
	})
	return master, slave
}

func state(t *testing.T, f *os.File) unix.Termios {
	t.Helper()
	s, err := unix.IoctlGetTermios(int(f.Fd()), getTermios)
	if err != nil {
		t.Fatal(err)
	}
	// macOS sets PENDIN when canonical mode resumes. This transient flag
	// describes pending input, not a setting controlled by the caller.
	s.Lflag &^= unix.PENDIN
	return *s
}

func TestRawMode(t *testing.T) {
	_, in := terminal(t)
	if !tty.IsTerminal(in) {
		t.Fatal("PTY input is a terminal")
	}
	original := state(t, in)
	restore, err := tty.MakeRaw(in, nil)
	if err != nil {
		t.Fatal(err)
	}
	if raw := state(t, in); raw.Lflag&(unix.ECHO|unix.ISIG|unix.ICANON) != 0 || raw.Oflag&unix.OPOST != 0 {
		t.Fatalf("unexpected raw flags: %+v", raw)
	}
	if err := restore(); err != nil || state(t, in) != original {
		t.Fatalf("restore: %v", err)
	}
	// An old restore must not undo another user's later change.
	err = tty.WithRaw(in, nil, func() error {
		if err := restore(); err != nil || state(t, in) == original {
			t.Fatalf("repeated restore changed the new session: %v", err)
		}
		return nil
	})
	if err != nil || state(t, in) != original {
		t.Fatalf("WithRaw: %v", err)
	}
}

func TestWithRawRestoresOnExit(t *testing.T) {
	_, in := terminal(t)
	original := state(t, in)
	for _, want := range []error{nil, errors.New("stream failed"), context.Canceled} {
		got := tty.WithRaw(in, nil, func() error {
			if state(t, in) == original {
				t.Fatal("callback ran in cooked mode")
			}
			if want == context.Canceled {
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				<-ctx.Done()
				return ctx.Err()
			}
			return want
		})
		if got != want || state(t, in) != original {
			t.Fatalf("after %v: err=%v, restored=%v", want, got, state(t, in) == original)
		}
	}

	func() {
		defer func() {
			if recover() != "panic" || state(t, in) != original {
				t.Fatal("panic should propagate after restoration")
			}
		}()
		_ = tty.WithRaw(in, nil, func() error { panic("panic") })
	}()
}

func TestWithRawReportsRestoreFailure(t *testing.T) {
	_, in := terminal(t)
	failure := errors.New("stream failed")
	err := tty.WithRaw(in, nil, func() error {
		in.Close()
		return failure
	})
	if !errors.Is(err, failure) || !errors.Is(err, os.ErrClosed) {
		t.Fatalf("got %v, want callback and restore errors", err)
	}
}

func setSize(t *testing.T, master *os.File, size tty.Size) {
	t.Helper()
	if err := pty.Setsize(master, &pty.Winsize{Rows: uint16(size.Height), Cols: uint16(size.Width)}); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGWINCH); err != nil {
		t.Fatal(err)
	}
}

func TestWatchSize(t *testing.T) {
	master, in := terminal(t)
	first := tty.Size{Width: 80, Height: 24}
	second := tty.Size{Width: 120, Height: 40}
	setSize(t, master, first)
	if size, ok := tty.GetSize(nil, in); !ok || size != first {
		t.Fatalf("GetSize returned %+v, %v", size, ok)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	files := []*os.File{nil, in}
	sizes := tty.WatchSize(ctx, files...)
	files[1] = nil // The caller can reuse its arguments.
	expect := func(want tty.Size) {
		t.Helper()
		select {
		case size, ok := <-sizes:
			if !ok || size != want {
				t.Fatalf("got %+v, %v, want %+v", size, ok, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for %+v", want)
		}
	}
	expect(first)
	setSize(t, master, first)
	select {
	case duplicate := <-sizes:
		t.Fatalf("duplicate resize: %+v", duplicate)
	case <-time.After(20 * time.Millisecond):
	}
	setSize(t, master, second)
	expect(second)
	setSize(t, master, first)
	expect(first)
	cancel()
	assertClosed(t, sizes)
}

func TestWatchSizeCancelWithoutReader(t *testing.T) {
	master, in := terminal(t)
	setSize(t, master, tty.Size{Width: 80, Height: 24})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sizes := tty.WatchSize(ctx, in)
	for deadline := time.Now().Add(5 * time.Second); len(sizes) == 0; {
		if time.Now().After(deadline) {
			t.Fatal("initial size was never queued")
		}
		time.Sleep(time.Millisecond)
	}
	setSize(t, master, tty.Size{Width: 120, Height: 36})
	cancel()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case _, ok := <-sizes:
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("blocked watcher didn't stop")
		}
	}
}
