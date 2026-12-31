package tui

import (
	"bytes"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/adrianliechti/go-cli/internal/paste"
)

const escTimeout = 30 * time.Millisecond

type inputReader struct {
	chunks <-chan []byte
	events chan<- Event
	done   <-chan struct{}

	buf           []byte
	pasting       bool
	pasted        []byte
	controlString byte
	controlEscape bool
}

func startInput(r io.Reader, events chan<- Event, done <-chan struct{}) {
	in := &inputReader{events: events, done: done}
	if r == os.Stdin {
		in.chunks = stdinChunks()
	} else {
		in.chunks = readChunks(r, done)
	}
	go in.run(done)
}

// A read that waits for a key cannot be called off, so terminals that follow
// one another share it.
var stdinChunks = sync.OnceValue(func() <-chan []byte { return readChunks(os.Stdin, nil) })

func readChunks(r io.Reader, done <-chan struct{}) <-chan []byte {
	chunks := make(chan []byte, 8)
	go func() {
		for {
			b := make([]byte, 4096)
			n, err := r.Read(b)
			if n > 0 {
				select {
				case chunks <- b[:n]:
				case <-done:
					return
				}
			}
			if err != nil {
				close(chunks)
				return
			}
		}
	}()
	return chunks
}

func (in *inputReader) run(done <-chan struct{}) {
	for {
		var timeout <-chan time.Time

		// A buffer holding a bare ESC (or an incomplete sequence) is ambiguous:
		// wait briefly for the rest before treating it as an Esc keypress.
		if in.controlString == 0 && !in.pasting && len(in.buf) > 0 && in.buf[0] == 0x1b && !in.complete() {
			timeout = time.After(escTimeout)
		}

		if len(in.buf) > 0 && timeout == nil {
			in.process()
			continue
		}

		select {
		case chunk, ok := <-in.chunks:
			if !ok {
				return
			}
			in.buf = append(in.buf, chunk...)
		case <-timeout:
			// The continuation may have arrived at the same instant the timer
			// fired; prefer it over misreading the sequence as a bare Esc.
			select {
			case chunk, ok := <-in.chunks:
				if !ok {
					return
				}
				in.buf = append(in.buf, chunk...)
			default:
				in.processBareEsc()
			}
		case <-done:
			return
		}
	}
}

// complete reports whether the leading escape sequence in the buffer is fully
// received.
func (in *inputReader) complete() bool {
	buf := in.buf
	if len(buf) < 2 {
		return false
	}

	switch buf[1] {
	case '[', 'O':
		for i := 2; i < len(buf); i++ {
			if buf[i] >= 0x40 && buf[i] <= 0x7e {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func (in *inputReader) emit(ev Event) {
	select {
	case in.events <- ev:
	case <-in.done:
	}
}

func (in *inputReader) processBareEsc() {
	in.buf = in.buf[1:]
	in.emit(KeyEvent{Key: KeyEsc})
	if len(in.buf) > 0 {
		in.process()
	}
}

func (in *inputReader) process() {
	for len(in.buf) > 0 {
		if in.pasting {
			in.consumePaste()
			continue
		}
		b := in.buf[0]
		if in.controlString != 0 {
			in.buf = in.buf[1:]
			if (in.controlString == ']' && b == '\a') || (in.controlEscape && b == '\\') {
				in.controlString = 0
			}
			in.controlEscape = b == 0x1b
			continue
		}

		if b == 0x1b {
			if !in.complete() {
				return
			}
			in.consumeEscape()
			continue
		}

		in.buf = in.buf[1:]

		switch {
		case b == 0x0d:
			in.emit(KeyEvent{Key: KeyEnter})
		case b == 0x09:
			in.emit(KeyEvent{Key: KeyTab})
		case b == 0x7f || b == 0x08:
			in.emit(KeyEvent{Key: KeyBackspace})
		case b < 0x20:
			in.emit(KeyEvent{Key: KeyCtrl, Rune: rune('a' + b - 1)})
		case b < utf8.RuneSelf:
			in.emit(KeyEvent{Key: KeyRune, Rune: rune(b)})
		default:
			in.consumeRune(b)
		}
	}
}

func (in *inputReader) consumeRune(first byte) {
	full := append([]byte{first}, in.buf...)
	r, size := utf8.DecodeRune(full)

	if r == utf8.RuneError && size <= 1 {
		if !utf8.FullRune(full) && len(full) < utf8.UTFMax {
			in.buf = full
			select {
			case chunk, ok := <-in.chunks:
				if ok {
					in.buf = append(in.buf, chunk...)
					b := in.buf[0]
					in.buf = in.buf[1:]
					in.consumeRune(b)
					return
				}
			case <-time.After(escTimeout):
			}
			in.buf = in.buf[1:]
			return
		}
		return
	}

	in.buf = full[size:]
	in.emit(KeyEvent{Key: KeyRune, Rune: r})
}

func (in *inputReader) consumeEscape() {
	buf := in.buf
	if len(buf) >= 2 && buf[1] == 0x1b {
		// Escape followed by Escape or another escape-encoded key. Keep the
		// second prefix for the next event instead of interpreting Alt+ESC.
		in.buf = buf[1:]
		in.emit(KeyEvent{Key: KeyEsc})
		return
	}
	if len(buf) >= 2 && strings.ContainsRune("]P_^X", rune(buf[1])) {
		// Late OSC/DCS replies are terminal protocol, not composer input.
		// Consume incrementally so an unterminated reply cannot grow a buffer.
		in.controlString = buf[1]
		in.controlEscape = false
		in.buf = buf[2:]
		return
	}

	if len(buf) >= 2 && buf[1] != '[' && buf[1] != 'O' {
		in.buf = buf[2:]
		b := buf[1]
		switch {
		case b == 0x0d:
			in.emit(KeyEvent{Key: KeyEnter, Alt: true})
		case b == 0x7f || b == 0x08:
			in.emit(KeyEvent{Key: KeyBackspace, Alt: true})
		case b < 0x20:
			in.emit(KeyEvent{Key: KeyCtrl, Rune: rune('a' + b - 1), Alt: true})
		default:
			in.emit(KeyEvent{Key: KeyRune, Rune: rune(b), Alt: true})
		}
		return
	}

	end := 2
	for end < len(buf) && !(buf[end] >= 0x40 && buf[end] <= 0x7e) {
		end++
	}
	if end >= len(buf) {
		return
	}

	seq := string(buf[2 : end+1])
	in.buf = buf[end+1:]

	switch {
	case strings.HasPrefix(seq, "<"):
		in.consumeMouse(seq)
	case seq == "I" || seq == "O":
		in.emit(FocusEvent{Focused: seq == "I"})
	case seq == "200~":
		in.pasting = true
	default:
		if key, ok := decodeKey(seq); ok {
			in.emit(key)
		}
	}
}

// consumePaste takes everything up to the end mark for text. An escape
// sequence in it must not hide that mark, or no key would work any more.
func (in *inputReader) consumePaste() {
	from := max(len(in.pasted)-len(paste.End), 0)
	in.pasted = append(in.pasted, in.buf...)
	in.buf = nil
	end := bytes.Index(in.pasted[from:], []byte(paste.End))
	if end < 0 {
		return
	}
	end += from
	in.buf = in.pasted[end+len(paste.End):]
	text := paste.Text(string(in.pasted[:end]))
	in.pasting, in.pasted = false, nil
	in.emit(PasteEvent{Text: text})
}

// consumeMouse handles SGR mouse reports ("<b;x;yM" / "<b;x;ym"): wheel
// motion, plus left-button press/drag/release for selection.
func (in *inputReader) consumeMouse(seq string) {
	body := seq[1 : len(seq)-1]
	release := seq[len(seq)-1] == 'm'

	parts := strings.Split(body, ";")
	if len(parts) != 3 {
		return
	}

	num := func(s string) int {
		n := 0
		for i := 0; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				return -1
			}
			n = n*10 + int(s[i]-'0')
		}
		return n
	}

	button, x, y := num(parts[0]), num(parts[1]), num(parts[2])
	if button < 0 {
		return
	}

	switch {
	case button == 64:
		in.emit(MouseEvent{Kind: MouseWheel, WheelDelta: -1, X: x, Y: y})
	case button == 65:
		in.emit(MouseEvent{Kind: MouseWheel, WheelDelta: 1, X: x, Y: y})
	case button&3 == 0 && release:
		in.emit(MouseEvent{Kind: MouseRelease, X: x, Y: y})
	case button&3 == 0 && button&32 != 0:
		in.emit(MouseEvent{Kind: MouseDrag, X: x, Y: y})
	case button&3 == 0:
		in.emit(MouseEvent{Kind: MousePress, X: x, Y: y})
	}
}
