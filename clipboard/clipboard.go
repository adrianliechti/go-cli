// Package clipboard exchanges text, files and images with other programs.
//
// It uses the tools of the system: PowerShell and the Windows API, pbcopy and
// osascript on macOS, wl-clipboard, xclip or xsel elsewhere. A program on
// another machine, or without such a tool, asks the terminal to copy instead.
package clipboard

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Content is what was copied last. Text and Image can be two forms of the
// same thing, such as cells of a spreadsheet.
type Content struct {
	// Files are the paths of copied files. Text and Image are empty then.
	Files []string
	Text  string
	// Image is a PNG, JPEG, GIF or WebP file.
	Image []byte
}

func (c Content) empty() bool { return len(c.Files) == 0 && c.Text == "" && len(c.Image) == 0 }

// ErrRemote means that the person sits at another machine, whose clipboard
// only reaches the program when they paste in the terminal.
var ErrRemote = errors.New("the clipboard is on another machine")

// Read returns the content of the clipboard, which is the zero value if there
// is nothing to use. It can take seconds.
func Read() (Content, error) {
	if remote() {
		return Content{}, ErrRemote
	}
	return read()
}

// Write copies the text. It can take seconds.
//
// The terminal is the one the person uses, for example os.Stdout. It is asked
// to copy, with an escape sequence, on another machine, inside tmux, which
// can be attached from one, and where the system has no way to copy. Whether
// it did is not known, and confirmed is false. With a nil terminal only the
// system is used.
func Write(text string, terminal io.Writer) (confirmed bool, err error) {
	local := ErrRemote
	if !remote() {
		local = write(text)
		if local == nil && !ssh() && !tmux() {
			return true, nil
		}
	}
	// The terminal comes second. It may set the same clipboard, and must not
	// do that while the system is still busy.
	err = writeTerminal(text, terminal)
	switch {
	case local == nil:
		return true, nil
	case err != nil:
		return false, fmt.Errorf("%w; %w", local, err)
	default:
		return false, nil
	}
}

func ssh() bool  { return os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" }
func tmux() bool { return os.Getenv("TMUX") != "" }

// A forwarded display brings the clipboard of the other machine along.
func remote() bool { return ssh() && !forwardedDisplay() }

// Terminals ignore, or choke on, more than this.
const maxSequence = 100_000

func writeTerminal(text string, terminal io.Writer) error {
	if tmux() && len(text) <= maxSequence && writeTmux(text) == nil {
		return nil
	}
	if terminal == nil {
		return errors.New("no terminal to copy with")
	}
	if len(text) > maxSequence {
		return fmt.Errorf("too much text for the terminal to copy: %d bytes, at most %d", len(text), maxSequence)
	}
	_, err := io.WriteString(terminal, sequence(text))
	return err
}

// tmux passes a buffer on to the terminals around it, unless its options or
// the terminal rule that out.
func writeTmux(text string) error {
	option, err := output("tmux", "show-options", "-gv", "set-clipboard")
	if err != nil {
		return err
	}
	info, err := output("tmux", "info")
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(option)) == "off" || bytes.Contains(info, []byte("Ms: [missing]")) {
		return errors.New("tmux does not pass the clipboard on")
	}
	return input(text, "tmux", "load-buffer", "-w", "-")
}

// sequence is OSC 52, wrapped for a multiplexer to hand it on unread.
func sequence(text string) string {
	osc := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\a"
	switch {
	case tmux():
		return "\x1bPtmux;\x1b" + osc + "\x1b\\"
	case os.Getenv("STY") != "":
		// GNU screen drops strings of more than 256 bytes and joins short ones.
		var out strings.Builder
		for len(osc) > 0 {
			n := min(len(osc), 252)
			out.WriteString("\x1bP" + osc[:n] + "\x1b\\")
			osc = osc[n:]
		}
		return out.String()
	default:
		return osc
	}
}

// Tools wait for as long as the program that owns the clipboard does not
// answer. PowerShell alone can need seconds to start.
const (
	timeout           = 3 * time.Second
	powerShellTimeout = 10 * time.Second

	powerShell = "powershell.exe"
)

func output(name string, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	err := run(func(cmd *exec.Cmd) { cmd.Stdout, cmd.Stderr = &stdout, &stderr }, name, args...)
	if detail := strings.Join(strings.Fields(stderr.String()), " "); err != nil && detail != "" {
		err = fmt.Errorf("%w: %s", err, detail)
	}
	return stdout.Bytes(), err
}

// input leaves the output alone: a tool can stay to serve the text, and would
// keep it open.
func input(text, name string, args ...string) error {
	return run(func(cmd *exec.Cmd) { cmd.Stdin = strings.NewReader(text) }, name, args...)
}

func run(connect func(*exec.Cmd), name string, args ...string) error {
	limit := timeout
	if name == powerShell {
		limit = powerShellTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = time.Second
	detach(cmd)
	connect(cmd)
	err := cmd.Run()
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return fmt.Errorf("%s: no answer within %s", name, limit)
	case errors.Is(err, exec.ErrNotFound):
		return fmt.Errorf("%s is not installed", name)
	default:
		return fmt.Errorf("%s: %w", name, err)
	}
}

// join keeps to one line, unlike errors.Join.
func join(errs ...error) error {
	var messages []string
	for _, err := range errs {
		if err != nil {
			messages = append(messages, err.Error())
		}
	}
	if len(messages) == 0 {
		return nil
	}
	return errors.New(strings.Join(messages, "; "))
}
