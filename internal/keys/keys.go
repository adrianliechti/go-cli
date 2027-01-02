// Package keys decodes the keys that a terminal in raw mode sends.
package keys

import (
	"bufio"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/adrianliechti/go-cli/internal/paste"
)

// Key codes
const (
	Rune = iota // an ordinary character
	Enter
	ShiftEnter
	AltEnter
	Backspace
	Delete
	Tab
	Escape
	Space
	Up
	Down
	Left
	Right
	Home
	End
	PageUp
	PageDown
	Paste
	Unknown
)

// Ctrl with a letter, except for Backspace, Tab and Enter.
const (
	CtrlA = iota + 0x101
	CtrlB
	CtrlC
	CtrlD
	CtrlE
	CtrlF
	CtrlG
	_
	_
	CtrlJ
	CtrlK
	CtrlL
	_
	CtrlN
	CtrlO
	CtrlP
	CtrlQ
	CtrlR
	CtrlS
	CtrlT
	CtrlU
	CtrlV
	CtrlW
	CtrlX
	CtrlY
	CtrlZ
)

// Event is a key press or a paste.
type Event struct {
	Key   int
	Char  rune
	Mod   bool // an arrow key was pressed together with Alt or Ctrl
	Paste string
}

// Reader decodes keys. A read can contain multiple keys, or just part of a character, escape
// sequence or paste. Keep the unread bytes for the next event.
type Reader struct {
	input *bufio.Reader
	more  func(time.Duration) bool
}

// NewReader reads keys from r. If r has a method to wait for input, as
// tty.Reader does, it tells the Escape key from the start of a sequence.
func NewReader(r io.Reader) *Reader {
	reader := &Reader{input: bufio.NewReader(r), more: func(time.Duration) bool { return true }}
	if w, ok := r.(interface{ Wait(time.Duration) bool }); ok {
		reader.more = w.Wait
	}
	return reader
}

// Read returns the next key.
func (r *Reader) Read() (Event, error) {
	for need := 1; ; {
		_, err := r.input.Peek(need)
		if err != nil {
			return Event{}, err
		}
		buf, _ := r.input.Peek(r.input.Buffered())
		// Only an isolated ESC needs a timeout. A complete sequence or
		// bracketed paste may span any number of subsequent reads.
		if len(buf) == 1 && buf[0] == 27 && r.more(35*time.Millisecond) {
			if _, err := r.input.Peek(2); err != nil {
				r.input.Discard(1)
				return Event{Key: Escape}, nil
			}
			continue
		}
		event, n := parseKey(buf)
		if n == 0 {
			need = len(buf) + 1
			continue
		}
		r.input.Discard(n)
		if event.Key == Paste {
			event.Paste, err = r.readPaste()
		}
		return event, err
	}
}

// Consume the whole bracketed paste as data. In particular, neither line
// breaks nor control keys inside it can submit, cancel or answer a prompt.
func (r *Reader) readPaste() (string, error) {
	var text strings.Builder
	for {
		chunk, err := r.input.ReadString('~')
		if err == io.EOF {
			return "", io.ErrUnexpectedEOF
		}
		if err != nil {
			return "", err
		}
		chunk, done := strings.CutSuffix(chunk, paste.End)
		text.WriteString(chunk)
		if done {
			return paste.Text(text.String()), nil
		}
	}
}

// parseKey decodes the first key in buf and reports how many bytes it used;
// 0 means buf holds only the start of a key.
func parseKey(buf []byte) (event Event, n int) {
	b := buf[0]
	switch b {
	case 8, 127: // Backspace: DEL on Unix terminals, BS on some Windows consoles
		return Event{Key: Backspace}, 1
	case 9:
		return Event{Key: Tab, Char: '\t'}, 1
	case 10: // line feed
		return Event{Key: CtrlJ, Char: '\n'}, 1
	case 13: // carriage return
		return Event{Key: Enter, Char: '\n'}, 1
	case 27:
		return parseEscapeSequence(buf)
	case 32:
		return Event{Key: Space, Char: ' '}, 1
	}
	if b > 0 && b <= 26 {
		return Event{Key: CtrlA + int(b) - 1}, 1
	}
	if b < 32 {
		return Event{Key: Unknown}, 1
	}
	if b < 0x80 {
		return Event{Char: rune(b)}, 1
	}
	if !utf8.FullRune(buf) {
		return Event{}, 0
	}
	r, size := utf8.DecodeRune(buf)
	if r == utf8.RuneError && size == 1 || unicode.IsControl(r) {
		return Event{Key: Unknown}, size
	}
	return Event{Char: r}, size
}

// Final bytes of the keys that CSI and SS3 sequences have in common.
var finals = map[byte]int{'A': Up, 'B': Down, 'C': Right, 'D': Left, 'H': Home, 'F': End}

// Numbers of the keys that end in "~".
var numbers = map[int]int{1: Home, 7: Home, 4: End, 8: End, 3: Delete, 5: PageUp, 6: PageDown, 200: Paste}

// parseEscapeSequence decodes an ANSI escape sequence at the start of buf.
func parseEscapeSequence(buf []byte) (event Event, n int) {
	if len(buf) < 2 {
		return Event{Key: Escape}, 1
	}

	switch buf[1] {
	case '[': // CSI: ESC [ parameters final, with a final byte from @ to ~
		end := 2
		for end < len(buf) && (buf[end] < 0x40 || buf[end] > 0x7e) {
			end++
		}
		if end == len(buf) {
			return Event{}, 0
		}
		params := splitCSI(string(buf[2:end]))
		modifier := 0
		if len(params) >= 2 {
			modifier = params[1]
		}
		switch final := buf[end]; {
		case finals[final] != 0:
			return Event{Key: finals[final], Mod: modifier >= 3}, end + 1
		case final == '~' && numbers[params[0]] != 0:
			return Event{Key: numbers[params[0]]}, end + 1
		case final == 'u' && params[0] == 13 && modifier == 2: // e.g. ESC [ 13 ; 2 u
			return Event{Key: ShiftEnter, Char: '\n'}, end + 1
		case final == 'u' && params[0] == 13 && modifier == 3:
			return Event{Key: AltEnter, Char: '\n'}, end + 1
		}
		return Event{Key: Unknown}, end + 1

	case 'O': // SS3: ESC O final, an alternate form of arrow keys
		if len(buf) < 3 {
			return Event{}, 0
		}
		if key := finals[buf[2]]; key != 0 {
			return Event{Key: key}, 3
		}
		return Event{Key: Unknown}, 3

	case 13: // Alt+Enter in terminals that prefix ESC
		return Event{Key: AltEnter, Char: '\n'}, 2
	}

	// Escape followed by an ordinary key: Escape now, the key next.
	return Event{Key: Escape}, 1
}

// splitCSI splits a CSI parameter string like "13;2" into integers
func splitCSI(s string) []int {
	var result []int
	var current int
	for _, c := range s {
		if c >= '0' && c <= '9' {
			current = current*10 + int(c-'0')
		} else if c == ';' {
			result = append(result, current)
			current = 0
		}
	}
	result = append(result, current)
	return result
}
