//go:build darwin || linux

package tui

import (
	"io"
	"testing"
	"time"

	"github.com/adrianliechti/go-cli/pty"
	"github.com/adrianliechti/go-cli/tty"
)

func TestStopLeavesTheNextKey(t *testing.T) {
	master, file, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer master.Close()
	defer file.Close()
	go io.Copy(io.Discard, master)
	for range 20 {
		terminal := NewVirtualTerminal(file, file, 80, 24)
		if err := terminal.Start(); err != nil {
			t.Fatal(err)
		}
		io.WriteString(master, "q")
		if ev := <-terminal.Events(); ev != (KeyEvent{Key: KeyRune, Rune: 'q'}) {
			t.Fatalf("got %+v", ev)
		}
		terminal.Stop()

		io.WriteString(master, "next\n")
		reader, err := tty.NewReader(file)
		if err != nil {
			t.Fatal(err)
		}
		time.AfterFunc(10*time.Second, reader.Cancel)
		b := make([]byte, 16)
		if n, err := reader.Read(b); string(b[:n]) != "next\n" || err != nil {
			t.Fatalf("read %q, %v", b[:n], err)
		}
	}
}
