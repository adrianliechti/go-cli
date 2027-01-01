//go:build darwin || linux || windows

package cli_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/adrianliechti/go-cli"
	"github.com/adrianliechti/go-cli/pty"
	"github.com/adrianliechti/go-cli/termtext"
)

// The test binary is also the program that prints.
func TestColorProgram(t *testing.T) {
	if os.Getenv("GO_CLI_COLOR_PROGRAM") == "" {
		return
	}
	cli.Title("title")
	cli.Info("info")
	cli.Done("done")
	cli.Fields([][2]string{{"label", "value"}})
	cli.Table([]string{"head"}, [][]string{{"cell"}})
	cli.Run("works", func() error { return nil })
	cli.Run("breaks", func() error { return errors.New("") })
	fmt.Println(cli.Mocha.Red.Color("color") + cli.Mocha.Red.Bg("background"))

	cli.Debug("debug")
	cli.Warn("warn")
	cli.Error("error")
	cli.Failed("failed")
	os.Exit(0)
}

const (
	plainOut = "title\ninfo\n✓ done\n  label  value\n┌──────┐\n│ head │\n├──────┤\n│ cell │\n└──────┘\n✓ works\n✗ breaks\ncolorbackground\n"
	plainErr = "debug\nwarn\nerror\n✗ failed\n"
)

func colorProgram(env ...string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestColorProgram$")
	cmd.Env = append(os.Environ(), "GO_CLI_COLOR_PROGRAM=1", "TERM=xterm-256color", "NO_COLOR=")
	cmd.Env = append(cmd.Env, env...)
	return cmd
}

func TestColorRedirected(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd := colorProgram()
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if got := stdout.String(); got != plainOut {
		t.Errorf("stdout = %q, want %q", got, plainOut)
	}
	if got := stderr.String(); got != plainErr {
		t.Errorf("stderr = %q, want %q", got, plainErr)
	}
}

func TestColorTerminal(t *testing.T) {
	for name, tt := range map[string]struct {
		env  string
		want bool
	}{
		"default":  {"NO_COLOR=", true},
		"no color": {"NO_COLOR=1", false},
	} {
		t.Run(name, func(t *testing.T) {
			term, err := pty.StartTerminal(colorProgram(tt.env), pty.Winsize{Cols: 80, Rows: 50})
			if err != nil {
				t.Skip(err)
			}
			defer term.Close()
			data, err := io.ReadAll(term)
			if err != nil {
				t.Fatal(err)
			}
			if err := term.Wait(); err != nil {
				t.Fatal(err)
			}
			for _, text := range []string{"title", "done", "value", "cell", "works", "breaks", "color", "background", "debug", "warn", "error", "failed"} {
				if !strings.Contains(termtext.Strip(string(data)), text) {
					t.Errorf("%q is missing in %q", text, data)
				}
			}
			// The cursor is hidden while something is running, so only look for
			// the sequences that set colors.
			if got := strings.Contains(string(data), "\x1b[38;"); got != tt.want {
				t.Errorf("colors = %v, want %v: %q", got, tt.want, data)
			}
		})
	}
}
