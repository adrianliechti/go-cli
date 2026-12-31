//go:build darwin || linux

package tty_test

import (
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/adrianliechti/go-cli/tty"
)

// answer plays the terminal on the other end of master.
func answer(t *testing.T, master *os.File, parts ...string) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		var asked strings.Builder
		buf := make([]byte, 64)
		for !strings.Contains(asked.String(), "\x1b]11;?\a") {
			n, err := master.Read(buf)
			if err != nil {
				t.Error(err)
				return
			}
			asked.Write(buf[:n])
		}
		for _, part := range parts {
			io.WriteString(master, part)
			time.Sleep(time.Millisecond)
		}
	}()
	t.Cleanup(func() { <-done })
}

func TestIsLightAsksTheTerminal(t *testing.T) {
	t.Setenv("COLORFGBG", "15;0")
	for color, want := range map[string]bool{"ffff": true, "1010": false} {
		master, slave := terminal(t)
		before := state(t, slave)
		answer(t, master, "\x1b]11;rgb:", color+"/", color+"/", color, "\x1b", "\\")
		if got := tty.IsLight(slave, slave); got != want {
			t.Errorf("%s: got %t", color, got)
		}
		if state(t, slave) != before {
			t.Error("the terminal stays in raw mode")
		}
	}
}

func TestIsLightWithoutAnswer(t *testing.T) {
	t.Setenv("COLORFGBG", "0;15")
	master, slave := terminal(t)
	answer(t, master)
	start := time.Now()
	if !tty.IsLight(slave, slave) {
		t.Error("the variable does not count")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("it took %v", d)
	}
	// What follows belongs to the program.
	io.WriteString(master, "input\n")
	buf := make([]byte, 64)
	if n, err := slave.Read(buf); err != nil || string(buf[:n]) != "input\n" {
		t.Errorf("read %q, %v", buf[:n], err)
	}
}
