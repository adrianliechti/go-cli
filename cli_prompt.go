package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/adrianliechti/go-cli/internal/keys"
	"github.com/adrianliechti/go-cli/termtext"
	"github.com/adrianliechti/go-cli/tty"
)

// Serialize changes to the terminal and preserve typeahead across prompts
// reading the same input stream.
var terminalInput struct {
	sync.Mutex
	file *os.File
	keys *keys.Reader
}

func withRawMode[T any](fn func(*prompt) (T, error)) (result T, err error) {
	terminalInput.Lock()
	defer terminalInput.Unlock()

	restore, err := tty.MakeRaw(os.Stdin, os.Stdout)
	if err != nil {
		return result, err
	}
	defer func() {
		if e := restore(); e != nil {
			err = errors.Join(err, e)
		}
	}()
	if IsTerminal() {
		fmt.Print("\x1b[?2004h")
		defer fmt.Print("\x1b[?2004l")
	}
	if terminalInput.file != os.Stdin {
		reader, err := tty.NewReader(os.Stdin)
		if err != nil {
			return result, err
		}
		terminalInput.file, terminalInput.keys = os.Stdin, keys.NewReader(reader)
	}
	return fn(&prompt{keys: terminalInput.keys, out: os.Stdout, width: 80, height: 23})
}

// Leave the row below the prompt for the cursor so that scrolling never
// moves the top of the prompt off-screen.
type prompt struct {
	keys          *keys.Reader
	out           io.Writer
	width, height int
	lines         int
}

func (v *prompt) write(s string) { io.WriteString(v.out, s) }

func (v *prompt) start() {
	v.clear()
	if f, ok := v.out.(*os.File); ok {
		if size, ok := tty.GetSize(f); ok {
			v.width, v.height = size.Width, max(1, size.Height-1)
		}
	}
}

func (v *prompt) line(s string) {
	if v.lines < v.height {
		v.write("\r" + escClearRight + termtext.Truncate(singleLine(s), v.width, "…") + "\r\n")
		v.lines++
	}
}

func (v *prompt) clear() {
	if v.lines > 0 {
		v.write(strings.Repeat("\033[A\r"+escClearRight, v.lines))
		v.lines = 0
	}
}

func (v *prompt) read() (keys.Event, error) {
	event, err := v.keys.Read()
	if event.Key == keys.CtrlC {
		err = ErrUserAborted
	}
	if err != nil {
		if v.lines == 0 {
			v.write("\r" + escClearRight)
		}
		v.clear()
	}
	return event, err
}

func (v *prompt) answered(label, value string) {
	v.clear()
	line := markDone() + " "
	if label != "" {
		line += bold(label) + "  "
	}
	v.line(line + themeText(value))
}

// window keeps the cursor visible while moving or narrowing a list.
func window(total, cursor, offset, rows int) (start, end int) {
	rows = max(1, rows)
	start = max(0, cursor-rows+1, min(offset, cursor, total-rows))
	return start, min(start+rows, total)
}

// Show the editable end of a long plain-text line.
func tailText(s string, columns int) string {
	if columns < 1 {
		return ""
	}
	width := termtext.Width(s)
	if width <= columns {
		return s
	}
	for cluster, cells := range termtext.Graphemes(s) {
		width -= cells
		s = s[len(cluster):]
		if width < columns {
			break
		}
	}
	return "…" + s
}

func pageInfo(start, end, total int) string {
	return fmt.Sprintf("%d–%d of %d", start+1, end, total)
}
