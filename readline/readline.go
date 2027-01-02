// Package readline reads lines from a terminal and lets the user edit them, with
// a history, search and completion. It uses the keys of Bash.
package readline

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"unicode"

	"github.com/adrianliechti/go-cli/internal/keys"
	"github.com/adrianliechti/go-cli/termtext"
	"github.com/adrianliechti/go-cli/tty"
)

// ErrInterrupt is returned when the user pressed Ctrl+C.
var ErrInterrupt = errors.New("interrupted")

// Editor reads lines. The zero value uses standard input and output.
type Editor struct {
	// In and Out replace standard input and output. If In is not a terminal,
	// lines are read from it as they are.
	In, Out *os.File

	// History has the lines that the user can go back to, with the oldest
	// first. The editor only reads it. A line may contain line breaks.
	History []string

	// Complete returns the texts that can replace line[start:pos], where pos is
	// the cursor. The editor inserts what they have in common. It lists them if
	// that is nothing new and the user presses Tab again.
	Complete func(line string, pos int) (start int, candidates []string)
}

// Read asks for a line and returns it without its line break. At the end of
// input, and for Ctrl+D on an empty line, the error is io.EOF. Input after the
// line stays unread for the program that comes next.
func (e *Editor) Read(ctx context.Context, prompt string) (string, error) {
	in, out := e.In, e.Out
	if in == nil {
		in = os.Stdin
	}
	if out == nil {
		out = os.Stdout
	}
	reader, err := tty.NewReader(in)
	if err != nil {
		return "", err
	}
	stop := context.AfterFunc(ctx, reader.Cancel)
	defer func() {
		if !stop() {
			reader.Cancel() // waits until the function above is done
		}
		reader.Close()
	}()
	var line string
	if tty.IsTerminal(in) {
		err = tty.WithRaw(in, out, func() error {
			s := &session{editor: e, keys: keys.NewReader(oneByte{reader}), prompt: prompt}
			s.view.out, s.view.size = out, func() (tty.Size, bool) { return tty.GetSize(out, in) }
			line, err = s.run()
			return err
		})
	} else if _, err = io.WriteString(out, prompt); err == nil {
		line, err = readLine(oneByte{reader})
	}
	if errors.Is(err, tty.ErrCanceled) {
		err = ctx.Err()
	}
	return line, err
}

// oneByte never takes more than it is asked for, since what follows the line can
// be input for another program.
type oneByte struct{ *tty.Reader }

func (r oneByte) Read(p []byte) (int, error) { return r.Reader.Read(p[:min(1, len(p))]) }

func readLine(r io.Reader) (string, error) {
	var line []byte
	for b := make([]byte, 1); ; {
		if _, err := r.Read(b); err != nil {
			if err == io.EOF && len(line) > 0 {
				err = nil
			}
			return string(line), err
		}
		if b[0] == '\n' {
			return strings.TrimSuffix(string(line), "\r"), nil
		}
		line = append(line, b[0])
	}
}

// session edits one line.
type session struct {
	editor *Editor
	keys   *keys.Reader
	prompt string
	view   view

	text string
	pos  int // of the cursor in text

	lines   []string // history with changes, and the new line at the end
	current int      // index in lines
	killed  string   // text that Ctrl+Y inserts
}

func (s *session) run() (string, error) {
	s.lines = append(slices.Clone(s.editor.History), "")
	s.current = len(s.lines) - 1

	s.view.start()
	defer s.view.write("\x1b[?2004l")
	var last, event keys.Event
	for {
		s.view.draw(s.prompt, s.text, s.pos)
		var err error
		last = event
		if event, err = s.keys.Read(); err != nil {
			s.finish("")
			return "", err
		}
		if event.Key == keys.CtrlR {
			if event, err = s.search(); err != nil {
				s.finish("")
				return "", err
			}
		}
		// Escape and a key are the same as the key with Alt.
		if last.Key == keys.Escape && s.alt(event) {
			event = keys.Event{Key: keys.Unknown}
			continue
		}
		switch event.Key {
		case keys.Enter, keys.CtrlJ:
			s.finish("")
			return s.text, nil
		case keys.CtrlC:
			s.finish("^C")
			return "", ErrInterrupt
		case keys.CtrlD:
			if s.text == "" {
				s.finish("")
				return "", io.EOF
			}
			s.delete(s.pos, s.next())
		case keys.Tab:
			s.complete(last.Key == keys.Tab)
		default:
			s.edit(event)
		}
	}
}

// finish leaves the cursor on the line after the text.
func (s *session) finish(mark string) {
	s.pos = len(s.text)
	s.view.draw(s.prompt, s.text, s.pos)
	s.view.write(mark + "\r\n")
}

func (s *session) edit(event keys.Event) {
	switch event.Key {
	case keys.Left, keys.CtrlB:
		if event.Mod {
			s.pos = s.wordLeft(isWord)
		} else {
			s.pos = s.previous()
		}
	case keys.Right, keys.CtrlF:
		if event.Mod {
			s.pos = s.wordRight()
		} else {
			s.pos = s.next()
		}
	case keys.Home, keys.CtrlA:
		s.pos = s.lineStart()
	case keys.End, keys.CtrlE:
		s.pos = s.lineEnd()
	case keys.Up, keys.CtrlP:
		if start := s.lineStart(); start > 0 {
			s.moveTo(s.pos-start, strings.LastIndexByte(s.text[:start-1], '\n')+1)
		} else {
			s.recall(s.current - 1)
		}
	case keys.Down, keys.CtrlN:
		if end := s.lineEnd(); end < len(s.text) {
			s.moveTo(s.pos-s.lineStart(), end+1)
		} else {
			s.recall(s.current + 1)
		}
	case keys.PageUp:
		s.recall(0)
	case keys.PageDown:
		s.recall(len(s.lines) - 1)
	case keys.Backspace:
		s.delete(s.previous(), s.pos)
	case keys.Delete:
		s.delete(s.pos, s.next())
	case keys.CtrlK:
		s.kill(s.pos, s.lineEnd())
	case keys.CtrlU:
		s.kill(s.lineStart(), s.pos)
	case keys.CtrlW:
		s.kill(s.wordLeft(func(r rune) bool { return !unicode.IsSpace(r) }), s.pos)
	case keys.CtrlY:
		s.insert(s.killed)
	case keys.CtrlL:
		s.view.write("\x1b[H\x1b[2J")
		s.view.row, s.view.drawn = 0, false
	case keys.Paste:
		s.insert(event.Paste)
	case keys.ShiftEnter, keys.AltEnter:
		s.insert("\n")
	default:
		if event.Char >= ' ' {
			s.insert(string(event.Char))
		}
	}
}

// alt handles a key that was pressed with Alt.
func (s *session) alt(event keys.Event) bool {
	switch {
	case event.Key == keys.Backspace:
		s.kill(s.wordLeft(isWord), s.pos)
	case event.Char == 'b':
		s.pos = s.wordLeft(isWord)
	case event.Char == 'f':
		s.pos = s.wordRight()
	case event.Char == 'd':
		s.kill(s.pos, s.wordRight())
	case event.Char == '<':
		s.recall(0)
	case event.Char == '>':
		s.recall(len(s.lines) - 1)
	default:
		return false
	}
	return true
}

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// wordLeft returns the start of the word in front of the cursor.
func (s *session) wordLeft(isWord func(rune) bool) int {
	text := strings.TrimRightFunc(s.text[:s.pos], func(r rune) bool { return !isWord(r) })
	return len(strings.TrimRightFunc(text, isWord))
}

// wordRight returns the end of the word behind the cursor.
func (s *session) wordRight() int {
	text := strings.TrimLeftFunc(s.text[s.pos:], func(r rune) bool { return !isWord(r) })
	return len(s.text) - len(strings.TrimLeftFunc(text, isWord))
}

func (s *session) lineStart() int { return strings.LastIndexByte(s.text[:s.pos], '\n') + 1 }

func (s *session) lineEnd() int {
	if i := strings.IndexByte(s.text[s.pos:], '\n'); i >= 0 {
		return s.pos + i
	}
	return len(s.text)
}

// moveTo moves the cursor to an offset in the line that begins at start.
func (s *session) moveTo(offset, start int) {
	s.pos = start
	for end := s.lineEnd(); s.pos < end && s.pos-start < offset; {
		s.pos = s.next()
	}
}

func (s *session) next() int {
	size, _ := termtext.Next(s.text[s.pos:])
	return s.pos + size
}

func (s *session) previous() int {
	return len(termtext.TrimLast(s.text[:s.pos]))
}

func (s *session) insert(text string) {
	s.text = s.text[:s.pos] + text + s.text[s.pos:]
	s.pos += len(text)
}

func (s *session) delete(from, to int) {
	s.text = s.text[:from] + s.text[to:]
	s.pos = from
}

func (s *session) kill(from, to int) {
	if from < to {
		s.killed = s.text[from:to]
		s.delete(from, to)
	}
}

// recall shows another line of the history. Changes to the one before stay
// until the user is done.
func (s *session) recall(index int) {
	if index < 0 || index >= len(s.lines) || index == s.current {
		return
	}
	s.lines[s.current] = s.text
	s.current, s.text = index, s.lines[index]
	s.pos = len(s.text)
}

// search finds lines of the history while the user types a part of them. It
// returns the key that ended the search, for the editor to handle.
func (s *session) search() (keys.Event, error) {
	s.lines[s.current] = s.text
	text, pos, current := s.text, s.pos, s.current
	query, failed := "", false
	// find goes back from a line to one with the query.
	find := func(from int) {
		for i := from; i >= 0 && query != ""; i-- {
			if at := strings.LastIndex(s.lines[i], query); at >= 0 {
				s.current, s.text, s.pos, failed = i, s.lines[i], at, false
				return
			}
		}
		failed = query != ""
	}
	for {
		prompt := "(reverse-i-search)`"
		if failed {
			prompt = "(failed reverse-i-search)`"
		}
		s.view.draw(prompt+query+"': ", s.text, s.pos)
		event, err := s.keys.Read()
		if err != nil {
			return event, err
		}
		switch {
		case event.Key == keys.CtrlR:
			if query != "" {
				find(s.current - 1)
			}
		case event.Key == keys.Backspace:
			query = termtext.TrimLast(query)
			s.current = current
			find(current)
		case event.Key == keys.CtrlG:
			s.text, s.pos, s.current = text, pos, current
			return keys.Event{Key: keys.Unknown}, nil
		case event.Char >= ' ':
			query += string(event.Char)
			find(s.current)
		case event.Key == keys.Paste:
			query += strings.ReplaceAll(event.Paste, "\n", " ")
			find(s.current)
		default:
			return event, nil
		}
	}
}

// complete extends the word in front of the cursor.
func (s *session) complete(again bool) {
	if s.editor.Complete == nil {
		return
	}
	start, candidates := s.editor.Complete(s.text, s.pos)
	if len(candidates) == 0 || start < 0 || start > s.pos {
		s.view.write("\a")
		return
	}
	common := candidates[0]
	for _, candidate := range candidates[1:] {
		common = commonPrefix(common, candidate)
	}
	word := s.text[start:s.pos]
	switch {
	case common != word && strings.HasPrefix(common, word) || len(candidates) == 1:
		s.delete(start, s.pos)
		s.insert(common)
	case again:
		s.view.list(candidates, strings.LastIndexByte(common, '/')+1)
	default:
		s.view.write("\a")
	}
}

// commonPrefix returns the characters that both texts start with.
func commonPrefix(a, b string) string {
	n := 0
	for n < len(a) && n < len(b) {
		size, _ := termtext.Next(a[n:])
		if !strings.HasPrefix(b[n:], a[n:n+size]) {
			break
		}
		n += size
	}
	return a[:n]
}
