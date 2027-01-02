package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"unicode"

	"github.com/adrianliechti/go-cli/termtext"
	"github.com/adrianliechti/go-cli/tty"
)

// Pos is a cell of the screen, counted from 0.
type Pos struct {
	Row int
	Col int
}

// Terminal gives a program the whole screen. Call its methods from a single
// goroutine, except for Write.
type Terminal struct {
	in  io.Reader
	out io.Writer

	writing sync.Mutex

	events   chan Event
	done     chan struct{}
	stopOnce sync.Once
	restore  func() error // from raw mode
	reader   *tty.Reader  // of in, if that is a file
	stopped  <-chan struct{}
	unwatch  func()

	width  int
	height int
	frame  []string // what the screen shows
	mouse  bool
	title  string
}

const (
	enterScreen = "\x1b[?1049h\x1b[?25l\x1b[2J\x1b[H"
	leaveScreen = "\x1b[?1049l"
	saveTitle   = "\x1b[22;0t"
	resetTitle  = "\x1b[23;0t"
	// Pasted line breaks must not look like Enter, and a program that knows
	// it is in the background can send a notification.
	enableReports  = "\x1b[?2004h\x1b[?1004h"
	disableReports = "\x1b[?1004l\x1b[?2004l"
	// Tells Shift+Enter from Enter in terminals that can. The mode belongs
	// to the alternate screen, so it starts after and ends before it.
	pushKeyboard = "\x1b[>1u"
	popKeyboard  = "\x1b[<u"
	enableMouse  = "\x1b[?1000;1002;1006h"
	disableMouse = "\x1b[?1000;1002;1006l"
)

// NewTerminal uses standard input and output.
func NewTerminal() *Terminal {
	t := &Terminal{in: os.Stdin, out: os.Stdout, events: make(chan Event, 32), done: make(chan struct{})}
	t.width, t.height = 80, 24
	if size, ok := tty.GetSize(os.Stdout, os.Stdin); ok {
		t.width, t.height = size.Width, size.Height
	}
	return t
}

// NewVirtualTerminal uses other streams, for example in a test. It never
// changes size.
func NewVirtualTerminal(in io.Reader, out io.Writer, width, height int) *Terminal {
	return &Terminal{in: in, out: out, width: width, height: height, events: make(chan Event, 32), done: make(chan struct{})}
}

// Start takes over the screen and begins to send events. Defer Stop to give
// the screen back.
func (t *Terminal) Start() error {
	if in, _ := t.files(); in != nil {
		reader, err := tty.NewReader(in)
		if err != nil {
			return err
		}
		t.reader = reader
	}
	if err := t.enter(); err != nil {
		if t.reader != nil {
			t.reader.Close()
		}
		return err
	}
	if in, out := t.files(); in != nil && out != nil {
		ctx, cancel := context.WithCancel(context.Background())
		t.unwatch = cancel
		go t.watchResize(tty.WatchSize(ctx, out, in), tty.Size{Width: t.width, Height: t.height})
	}
	input := t.in
	if t.reader != nil {
		input = t.reader
	}
	t.stopped = startInput(input, t.events, t.done)
	return nil
}

// Stop restores the screen. It can be called more than once.
func (t *Terminal) Stop() {
	t.stopOnce.Do(func() {
		close(t.done)
		if t.reader != nil {
			// The next key belongs to whatever follows this program.
			t.reader.Cancel()
			if t.stopped != nil {
				<-t.stopped
			}
			t.reader.Close()
		}
		if t.unwatch != nil {
			t.unwatch()
		}
		t.leave()
	})
}

// Suspend gives the screen back and stops the program until the shell
// continues it, which is what Ctrl+Z does in programs without raw mode.
// Render draws the whole screen after it. A program that no shell waits for
// just goes on. Suspend returns [errors.ErrUnsupported] on Windows, which has
// no such thing, and for a virtual terminal.
func (t *Terminal) Suspend() error {
	if in, out := t.files(); !canSuspend || in == nil || out == nil {
		return errors.ErrUnsupported
	}
	t.leave()
	stopProcess()
	return t.enter()
}

// files returns the streams that are files, and can be a terminal.
func (t *Terminal) files() (in, out *os.File) {
	in, _ = t.in.(*os.File)
	out, _ = t.out.(*os.File)
	return in, out
}

func (t *Terminal) enter() error {
	if in, out := t.files(); in != nil && out != nil {
		restore, err := tty.MakeRaw(in, out)
		if err != nil {
			return err
		}
		t.restore = restore
	}
	t.write(saveTitle + enableReports + enterScreen + pushKeyboard)
	if t.title != "" {
		t.write(t.title)
	}
	if t.mouse {
		t.write(enableMouse)
	}
	t.frame = nil
	return nil
}

func (t *Terminal) leave() {
	if t.mouse {
		t.write(disableMouse)
	}
	t.write(popKeyboard + leaveScreen + disableReports + resetTitle + "\x1b[0m\x1b[?25h")
	if t.restore != nil {
		t.restore()
		t.restore = nil
	}
}

func (t *Terminal) write(s string) { io.WriteString(t, s) }

// Write sends an escape sequence that shows nothing, never in the middle of a
// frame. It is meant for clipboard.Write, which can run in the background.
func (t *Terminal) Write(p []byte) (int, error) {
	t.writing.Lock()
	defer t.writing.Unlock()
	return t.out.Write(p)
}

func (t *Terminal) Events() <-chan Event { return t.events }

func (t *Terminal) Size() (width, height int) { return t.width, t.height }

// Resized sets the size for the next frame, which is drawn from scratch.
func (t *Terminal) Resized(width, height int) {
	t.width, t.height = width, height
	t.frame = nil
}

// Only the program changes the size it draws with. The last size is kept
// here so that a change and its reversal both arrive.
func (t *Terminal) watchResize(sizes <-chan tty.Size, last tty.Size) {
	for size := range sizes {
		if size == last {
			continue
		}
		select {
		case t.events <- ResizeEvent{Width: size.Width, Height: size.Height}:
			last = size
		case <-t.done:
			return
		}
	}
}

// EnableMouse turns mouse events on or off. While they are on, the terminal's
// own text selection needs a modifier key.
func (t *Terminal) EnableMouse(on bool) {
	if t.mouse == on {
		return
	}
	t.mouse = on
	if on {
		t.write(enableMouse)
	} else {
		t.write(disableMouse)
	}
}

func (t *Terminal) MouseEnabled() bool { return t.mouse }

// SetTitle changes the title of the window until Stop.
func (t *Terminal) SetTitle(title string) {
	title = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, title)
	t.title = "\x1b]2;" + title + "\x1b\\"
	t.write(t.title)
}

// Bell asks for the terminal's audible or visual notification.
func (t *Terminal) Bell() { t.write("\a") }

// Render shows the lines from the top of the screen and writes only those
// that changed. Without a cursor position the cursor is hidden.
func (t *Terminal) Render(lines []string, cursor *Pos) {
	var out strings.Builder
	out.WriteString("\x1b[?2026h\x1b[?25l") // all at once, where supported

	frame := make([]string, max(t.height, 0))
	for i := range frame {
		if i < len(lines) {
			frame[i] = termtext.Truncate(lines[i], t.width, "")
		}
		if t.frame == nil || t.frame[i] != frame[i] {
			fmt.Fprintf(&out, "\x1b[%d;1H\x1b[2K%s\x1b[0m", i+1, frame[i])
		}
	}
	t.frame = frame

	if cursor != nil {
		row, col := min(max(cursor.Row, 0), max(t.height-1, 0)), min(max(cursor.Col, 0), max(t.width-1, 0))
		fmt.Fprintf(&out, "\x1b[%d;%dH\x1b[?25h", row+1, col+1)
	}
	out.WriteString("\x1b[?2026l")
	t.write(out.String())
}
