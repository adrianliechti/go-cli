//go:build darwin || linux

package readline

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/adrianliechti/go-cli/pty"
	"github.com/adrianliechti/go-cli/tty"
)

func TestTerminal(t *testing.T) {
	master, terminal, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer master.Close()
	defer terminal.Close()
	if err := pty.Setsize(terminal, &pty.Winsize{Rows: 24, Cols: 80}); err != nil {
		t.Fatal(err)
	}
	output := make(chan string, 1000)
	go func() {
		for b := make([]byte, 4096); ; {
			n, err := master.Read(b)
			if err != nil {
				return
			}
			output <- string(b[:n])
		}
	}()
	seen := ""
	expect := func(text string) {
		t.Helper()
		for timeout := time.After(10 * time.Second); !strings.Contains(seen, text); {
			select {
			case s := <-output:
				seen += s
			case <-timeout:
				t.Fatalf("no %q in %q", text, seen)
			}
		}
		seen = seen[strings.Index(seen, text)+len(text):]
	}
	e := &Editor{In: terminal, Out: terminal}
	type result struct {
		line string
		err  error
	}
	read := func(ctx context.Context) chan result {
		done := make(chan result, 1)
		go func() {
			line, err := e.Read(ctx, "$ ")
			done <- result{line, err}
		}()
		expect("$ ")
		return done
	}

	// What follows the line belongs to the next program, which has the
	// terminal in its normal mode again.
	done := read(t.Context())
	io.WriteString(master, "ab\x1b[D\x7fc\rnext\nrest\n")
	if r := <-done; r != (result{"cb", nil}) {
		t.Fatalf("got %+v", r)
	}
	reader, err := tty.NewReader(terminal)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	b := make([]byte, 5)
	if _, err := io.ReadFull(reader, b); string(b) != "next\n" || err != nil {
		t.Fatalf("next program read %q, %v", b, err)
	}
	if line, err := e.Read(t.Context(), "$ "); line != "rest" || err != nil {
		t.Fatalf("typed ahead: %q, %v", line, err)
	}

	// Cancellation takes no input and restores the terminal.
	ctx, cancel := context.WithCancel(t.Context())
	done = read(ctx)
	cancel()
	if r := <-done; r.err != context.Canceled {
		t.Fatalf("canceled read: %+v", r)
	}
	io.WriteString(master, "x\n")
	expect("x\r\n") // echoed
	if n, err := reader.Read(b); string(b[:n]) != "x\n" || err != nil {
		t.Fatalf("read %q, %v", b[:n], err)
	}
}

func TestRedirected(t *testing.T) {
	in, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	io.WriteString(w, "one\r\n\x1b[A two\n\nlast")
	w.Close()
	out, err := os.CreateTemp(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	e := &Editor{In: in, Out: out, History: []string{"x"}}
	for _, want := range []string{"one", "\x1b[A two", "", "last"} {
		if line, err := e.Read(t.Context(), "> "); line != want || err != nil {
			t.Fatalf("got %q, %v; want %q", line, err, want)
		}
	}
	if _, err := e.Read(t.Context(), "> "); err != io.EOF {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(out.Name()); string(data) != "> > > > > " {
		t.Fatalf("output %q", data)
	}
}
