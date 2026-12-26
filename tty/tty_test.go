package tty_test

import (
	"context"
	"errors"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/adrianliechti/go-cli/tty"
)

func TestRedirected(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "redirect")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	checkRedirected(t, f, f)
	if runtime.GOARCH == "wasm" {
		return // os.Pipe is unavailable.
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	checkRedirected(t, r, w)
}

func checkRedirected(t *testing.T, r, w *os.File) {
	t.Helper()
	if tty.IsTerminal(nil) || tty.IsTerminal(r) || tty.IsTerminal(w) {
		t.Fatal("unexpected terminal")
	}
	if _, ok := tty.GetSize(nil, r, w); ok {
		t.Fatal("got a size for redirected I/O")
	}
	assertClosed(t, tty.WatchSize(t.Context(), nil, r, w))
	if _, err := tty.MakeRaw(r, w); err == nil {
		t.Fatal("raw mode on redirected input succeeded")
	}
	sentinel := errors.New("stream ended")
	if err := tty.WithRaw(r, w, func() error { return sentinel }); err != sentinel {
		t.Fatalf("WithRaw returned %v, want callback error", err)
	}
}

func TestNoWatchAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	assertClosed(t, tty.WatchSize(ctx, os.Stdout, os.Stdin))
}

func assertClosed(t *testing.T, sizes <-chan tty.Size) {
	t.Helper()
	select {
	case s, ok := <-sizes:
		if ok {
			t.Fatalf("got size %+v after watching stopped", s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("watcher did not stop")
	}
}
