package cli

import (
	"bufio"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/adrianliechti/go-cli/termtext"
)

// Key codes
const (
	keyUnknown = iota
	keyEnter
	keyShiftEnter
	keyBackspace
	keyTab
	keyEscape
	keySpace
	keyUp
	keyDown
	keyLeft
	keyRight
	keyHome
	keyPageUp
	keyPageDown
	keyPaste
	keyEnd
	keyDelete
	keyCtrlA
	keyCtrlC
	keyCtrlD
	keyCtrlE
	keyCtrlJ
	keyCtrlK
	keyCtrlU
	keyCtrlW
	keyAltEnter
)

type keyEvent struct {
	key   int
	char  rune
	paste string
}

// A read can contain multiple keys, or just part of a character, escape
// sequence or paste. Keep the unread bytes for the next event.
type keyReader struct {
	input *bufio.Reader
	file  *os.File
}

func newKeyReader(r io.Reader) *keyReader {
	file, _ := r.(*os.File)
	return &keyReader{input: bufio.NewReader(r), file: file}
}

func (r *keyReader) read() (keyEvent, error) {
	for need := 1; ; {
		if _, err := r.input.Peek(need); err != nil {
			return keyEvent{}, err
		}
		buf, _ := r.input.Peek(r.input.Buffered())
		// Only an isolated ESC needs a timeout. A complete sequence or
		// bracketed paste may span any number of subsequent reads.
		if len(buf) == 1 && buf[0] == 27 && (r.file == nil || moreInput(r.file)) {
			if _, err := r.input.Peek(2); err != nil {
				r.input.Discard(1)
				return keyEvent{key: keyEscape}, nil
			}
			continue
		}
		key, char, n := parseKey(buf)
		if n == 0 {
			need = len(buf) + 1
			continue
		}
		r.input.Discard(n)
		if key == keyPaste {
			text, err := r.readPaste()
			return keyEvent{key: keyPaste, paste: text}, err
		}
		return keyEvent{key: key, char: char}, nil
	}
}

// Consume the whole bracketed paste as data. In particular, neither line
// breaks nor control keys inside it can submit, cancel or answer a prompt.
func (r *keyReader) readPaste() (string, error) {
	var text strings.Builder
	for {
		chunk, err := r.input.ReadString('~')
		if err == io.EOF {
			return "", io.ErrUnexpectedEOF
		}
		if err != nil {
			return "", err
		}
		chunk, done := strings.CutSuffix(chunk, "\x1b[201~")
		text.WriteString(chunk)
		if done {
			break
		}
	}
	s := strings.ReplaceAll(termtext.Strip(text.String()), "\r\n", "\n")
	return strings.Map(func(ch rune) rune {
		switch {
		case ch == '\r':
			return '\n'
		case ch != '\n' && ch != '\t' && unicode.IsControl(ch):
			return -1
		default:
			return ch
		}
	}, s), nil
}

var lineBreaks = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ")

func singleLine(s string) string {
	if !strings.ContainsAny(s, "\r\n\t") {
		return s
	}
	return lineBreaks.Replace(s)
}

// parseKey decodes the first key in buf and reports how many bytes it used;
// 0 means buf holds only the start of a key.
func parseKey(buf []byte) (key int, char rune, n int) {
	b := buf[0]
	switch b {
	case 1: // Ctrl+A
		return keyCtrlA, 0, 1
	case 3: // Ctrl+C
		return keyCtrlC, 0, 1
	case 4: // Ctrl+D
		return keyCtrlD, 0, 1
	case 5: // Ctrl+E
		return keyCtrlE, 0, 1
	case 8, 127: // Backspace: DEL on Unix terminals, BS on some Windows consoles
		return keyBackspace, 0, 1
	case 9: // Tab
		return keyTab, '\t', 1
	case 10: // Ctrl+J (line feed)
		return keyCtrlJ, '\n', 1
	case 11: // Ctrl+K
		return keyCtrlK, 0, 1
	case 13: // Enter (CR)
		return keyEnter, '\n', 1
	case 21: // Ctrl+U
		return keyCtrlU, 0, 1
	case 23: // Ctrl+W
		return keyCtrlW, 0, 1
	case 27:
		return parseEscapeSequence(buf)
	case 32: // Space
		return keySpace, ' ', 1
	}
	if b < 32 {
		return keyUnknown, 0, 1
	}
	if b < 0x80 {
		return keyUnknown, rune(b), 1
	}
	if !utf8.FullRune(buf) {
		return keyUnknown, 0, 0
	}
	r, size := utf8.DecodeRune(buf)
	if r == utf8.RuneError && size == 1 || unicode.IsControl(r) {
		return keyUnknown, 0, size
	}
	return keyUnknown, r, size
}

// parseEscapeSequence decodes an ANSI escape sequence at the start of buf.
func parseEscapeSequence(buf []byte) (key int, char rune, n int) {
	if len(buf) < 2 {
		return keyEscape, 0, 1
	}

	switch buf[1] {
	case '[': // CSI: ESC [ parameters final, with a final byte from @ to ~
		end := -1
		for i := 2; i < len(buf); i++ {
			if buf[i] >= 0x40 && buf[i] <= 0x7E {
				end = i
				break
			}
		}
		if end < 0 {
			return keyUnknown, 0, 0
		}
		params := splitCSI(string(buf[2:end]))
		switch buf[end] {
		case 'A':
			return keyUp, 0, end + 1
		case 'B':
			return keyDown, 0, end + 1
		case 'C':
			return keyRight, 0, end + 1
		case 'D':
			return keyLeft, 0, end + 1
		case 'H':
			return keyHome, 0, end + 1
		case 'F':
			return keyEnd, 0, end + 1
		case '~':
			if string(buf[2:end]) == "200" {
				return keyPaste, 0, end + 1
			}
			switch params[0] {
			case 1, 7:
				return keyHome, 0, end + 1
			case 3:
				return keyDelete, 0, end + 1
			case 5:
				return keyPageUp, 0, end + 1
			case 6:
				return keyPageDown, 0, end + 1
			case 4, 8:
				return keyEnd, 0, end + 1
			}
		case 'u': // CSI u: ESC [ code ; modifier u, e.g. Shift+Enter
			if len(params) >= 2 && params[0] == 13 {
				switch params[1] {
				case 2:
					return keyShiftEnter, '\n', end + 1
				case 3:
					return keyAltEnter, '\n', end + 1
				}
			}
		}
		return keyUnknown, 0, end + 1

	case 'O': // SS3: ESC O final, an alternate form of arrow keys
		if len(buf) < 3 {
			return keyUnknown, 0, 0
		}
		switch buf[2] {
		case 'A':
			return keyUp, 0, 3
		case 'B':
			return keyDown, 0, 3
		case 'C':
			return keyRight, 0, 3
		case 'D':
			return keyLeft, 0, 3
		case 'H':
			return keyHome, 0, 3
		case 'F':
			return keyEnd, 0, 3
		}
		return keyUnknown, 0, 3

	case 13: // Alt+Enter in terminals that prefix ESC
		return keyAltEnter, '\n', 2
	}

	// Escape followed by an ordinary key: Escape now, the key next.
	return keyEscape, 0, 1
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
