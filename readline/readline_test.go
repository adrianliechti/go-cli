package readline

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/adrianliechti/go-cli/internal/keys"
	"github.com/adrianliechti/go-cli/termtext"
	"github.com/adrianliechti/go-cli/tty"
)

// screen is a terminal that knows the sequences that the editor writes. It
// wraps like a real one: only once a character follows a full row.
type screen struct {
	t     *testing.T
	width int
	rows  [][]string
	y, x  int
	bells int
}

func (s *screen) put(cluster string, cells int) {
	if s.x+cells > s.width {
		s.y, s.x = s.y+1, 0
	}
	for len(s.rows) <= s.y {
		s.rows = append(s.rows, slices.Repeat([]string{" "}, s.width))
	}
	s.rows[s.y][s.x] = cluster
	for i := 1; i < cells; i++ {
		s.rows[s.y][s.x+i] = ""
	}
	s.x += cells
}

func (s *screen) Write(p []byte) (int, error) {
	text := string(p)
	for text != "" {
		if rest, ok := strings.CutPrefix(text, "\x1b["); ok {
			end := strings.IndexFunc(rest, func(r rune) bool { return r >= '@' && r <= '~' })
			n, err := strconv.Atoi(rest[:end])
			switch final := rest[end]; {
			case final == 'A' && err == nil:
				if s.y -= n; s.y < 0 {
					s.t.Errorf("cursor moved %d rows above the screen", -s.y)
					s.y = 0
				}
			case final == 'C' && err == nil:
				s.x = min(s.x, s.width-1) + n
			case final == 'H':
				s.y, s.x = 0, 0
			case final == 'J':
				if rest[:end] == "2" {
					s.rows = nil
				} else if len(s.rows) > s.y {
					s.rows = s.rows[:s.y+1]
					for x := s.x; x < s.width; x++ {
						s.rows[s.y][x] = " "
					}
				}
			case final == 'm' || final == 'h' || final == 'l':
			default:
				s.t.Errorf("unknown sequence %q", rest[:end+1])
			}
			text = rest[end+1:]
			continue
		}
		switch text[0] {
		case '\r':
			s.x = 0
		case '\n':
			s.y++
		case '\a':
			s.bells++
		default:
			size, cells := termtext.Next(text)
			if cells == 0 {
				s.t.Errorf("wrote %q", text[:size])
			}
			s.put(text[:size], cells)
			text = text[size:]
			continue
		}
		text = text[1:]
	}
	return len(p), nil
}

// String returns the rows, with a bar in front of the cursor.
func (s *screen) String() string {
	var rows []string
	for y := range max(len(s.rows), s.y+1) {
		row := slices.Repeat([]string{" "}, s.width+1)
		if y < len(s.rows) {
			copy(row, s.rows[y])
		}
		if y == s.y {
			row[s.x] = "|" + row[s.x]
		}
		rows = append(rows, strings.TrimRight(strings.Join(row, ""), " "))
	}
	return strings.Join(rows, "\n")
}

func edit(t *testing.T, e *Editor, width int, input string) (*screen, string, error) {
	t.Helper()
	out := &screen{t: t, width: width}
	s := &session{editor: e, prompt: "$ ", keys: keys.NewReader(strings.NewReader(input))}
	s.view.out, s.view.size = out, func() (tty.Size, bool) { return tty.Size{Width: width, Height: 8}, true }
	line, err := s.run()
	return out, line, err
}

func TestKeys(t *testing.T) {
	history := []string{"first", "second\nline", "echo third"}
	for _, tc := range []struct{ input, want string }{
		{"hello\r", "hello"},
		{"hello\n", "hello"},
		{"héllo 界🏳️‍🌈\x7f\x7f!\r", "héllo !"},
		{"ac\x1b[Db\r", "abc"},
		{"ac\x02b\x06d\r", "abcd"},
		{"bc\x01a\x05d\x1b[H1\x1b[F2\r", "1abcd2"},
		{"abc\x1b[D\x1b[D\x1b[3~\x04\r", "a"},
		{"abc\x1b[D\x0b!\r", "ab!"},
		{"abc\x1b[D\x15!\r", "!c"},
		{"one two-three \x17!\r", "one !"},
		{"one two-three \x1b\x7f!\r", "one two-!"},
		{"one two\x1bb\x1bb0\x1bf1\r", "0one1 two"},
		{"one two\x1b[1;5D\x1b[1;3D0\x1b[1;5C1\r", "0one1 two"},
		{"one two\x01\x1bd\x05\x19\r", " twoone"},
		{"é ü\x1bb\x1bb0\r", "0é ü"},
		{"\x1b[A\r", "echo third"},
		{"\x10\x10\x0e\r", "echo third"},
		{"new\x1b[A\x1b[B!\r", "new!"},
		{"\x1b[A!\x1b[A\x1b[B\x1b[B\x1b[A\r", "echo third!"},
		{"\x1b[A\x1b[A\x1b[AX\r", "secoXnd\nline"},
		{"\x1b[A\x1b[A\x1b[A\x1b[A\r", "first"},
		{"\x1b[5~\r", "first"},
		{"\x1b<\x1b>x\r", "x"},
		{"a\x1b[200~b\r\nc\x03\x1b[31m\x1b[201~d\r", "ab\ncd"},
		{"ab\x1b\rcde\x1b[Ax\x1b[By\x1b[A\x1b[A\r", "echo third"},
		{"abc\x1b\rde\x1b[Ax\r", "abxc\nde"},
		{"ab\x1a\x00\x1b[99~\x1b[1;2P\x1b\x1bc\r", "abc"},
		// Search.
		{"\x12irs\r", "first"},
		{"\x12e\x12\x12\r", "second\nline"},
		{"\x12ecx\x7f\x01>\r", ">echo third"},
		{"abc\x12fir\x07\r", "abc"},
		{"abc\x12zzz\r", "abc"},
		{"abc\x12\x12\r", "abc"},
		{"\x12li\x1b[200~ne\x1b[201~\x1b[D!\r", "second!\nline"},
	} {
		e := &Editor{History: history}
		if _, line, err := edit(t, e, 20, tc.input); line != tc.want || err != nil {
			t.Errorf("%q: got %q, %v; want %q", tc.input, line, err, tc.want)
		}
	}
	if !slices.Equal(history, []string{"first", "second\nline", "echo third"}) {
		t.Errorf("history changed to %q", history)
	}
}

func TestEnd(t *testing.T) {
	for _, tc := range []struct {
		input, screen string
		want          error
	}{
		{"\x04", "$\n|", io.EOF},
		{"ab\x03", "$ ab^C\n|", ErrInterrupt},
		{"ab\x12x\x03", "$ ab^C\n|", ErrInterrupt},
		{"ab", "$ ab\n|", io.EOF},
		{"ab\x1b[D\r", "$ ab\n|", nil},
	} {
		if out, _, err := edit(t, &Editor{}, 20, tc.input); err != tc.want || out.String() != tc.screen {
			t.Errorf("%q: %v, screen\n%s", tc.input, err, out)
		}
	}
}

func TestScreen(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"", "$ |"},
		{"abc\x1b[D", "$ ab|c"},
		{"abcdefg", "$ abcdefg|"},
		{"abcdefgh", "$ abcdefgh\n|"},
		{"abcdefgh\x1b[D", "$ abcdefg|h"},
		{"abcdefgh\x1b[D\x1b[D\x7f", "$ abcde|gh"},
		{"abcdefghij\x01", "$ |abcdefgh\nij"},
		{"abcdefghij\x01\x0b", "$ |"},
		{"abcdefgh\x1b\rij", "$ abcdefgh\nij|"},
		{"abcdefg界", "$ abcdefg\n界|"},
		{"ab\x1b\r\x1b\rcd\x1b[A", "$ ab\n|\ncd"},
		{"a\x1b[200~\tb\x1b[201~", "$ a    b|"},
		{"ab\x12", "(reverse-a\nb|"},
		{"a\x0cb", "$ ab|"},
		// Only the rows around the cursor fit.
		{strings.Repeat("a\x1b\r", 9) + "b", "a\na\na\na\na\na\na\nb|"},
		{strings.Repeat("a\x1b\r", 9) + "b\x01" + strings.Repeat("\x1b[A", 9), "$ |a\na\na\na\na\na\na\na"},
	} {
		out := &screen{t: t, width: 10}
		s := &session{editor: &Editor{}, prompt: "$ ", keys: keys.NewReader(strings.NewReader(tc.input))}
		stop := errors.New("stop")
		s.view.out, s.view.size = out, func() (tty.Size, bool) { return tty.Size{Width: 10, Height: 8}, true }
		// The screen before the end of the input moves to the next line.
		var shown string
		s.keys = keys.NewReader(io.MultiReader(strings.NewReader(tc.input), readerFunc(func([]byte) (int, error) {
			shown = out.String()
			return 0, stop
		})))
		if _, err := s.run(); err != stop {
			t.Fatal(err)
		}
		if shown != tc.want {
			t.Errorf("%q: screen\n%s\nwant\n%s", tc.input, shown, tc.want)
		}
	}
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

func TestStartsOnItsOwnLine(t *testing.T) {
	out := &screen{t: t, width: 10}
	io.WriteString(out, "abc")
	v := view{out: out, size: func() (tty.Size, bool) { return tty.Size{Width: 10, Height: 8}, true }}
	v.start()
	v.draw("$ ", "x", 1)
	if want := "abc⏎\n$ x|"; out.String() != want {
		t.Errorf("screen\n%s\nwant\n%s", out, want)
	}
}

func TestResize(t *testing.T) {
	out := &screen{t: t, width: 20}
	size := tty.Size{Width: 20, Height: 8}
	v := view{out: out, size: func() (tty.Size, bool) { return size, true }}
	text := strings.Repeat("x", 15)
	v.draw("$ ", text, len(text))
	// The terminal wraps the row, which leaves the cursor on the second one.
	size.Width, out.width = 10, 10
	out.rows, out.y, out.x = nil, 0, 0
	io.WriteString(out, "$ "+text)
	v.draw("$ ", text+"y", len(text)+1)
	if want := "$ xxxxxxxx\nxxxxxxxy|"; out.String() != want {
		t.Errorf("screen\n%s\nwant\n%s", out, want)
	}
}

func TestComplete(t *testing.T) {
	var names []string
	e := &Editor{Complete: func(line string, pos int) (int, []string) {
		start := strings.LastIndexByte(line[:pos], ' ') + 1
		var found []string
		for _, name := range names {
			if strings.HasPrefix(name, line[start:pos]) {
				found = append(found, name)
			}
		}
		return start, found
	}}
	for _, tc := range []struct {
		names         []string
		input, want   string
		screen, title string
	}{
		{[]string{"hello "}, "a he\t!\r", "a hello !", "$ a hello !\n|", "only one"},
		{[]string{"hello "}, "a he x\x1b[D\x1b[D\t\r", "a hello  x", "$ a hello  x\n|", "inside"},
		{[]string{"hello "}, "a b\t\r", "a b", "$ a b\n|", "none"},
		{[]string{"dir/one", "dir/other"}, "d\tn\t\r", "dir/one", "$ dir/one\n|", "common prefix"},
		{[]string{"dir/one ", "dir/other "}, "d\t\t\r", "dir/o", "$ dir/o\none    other\n$ dir/o\n|", "list"},
		{[]string{"a1", "a2", "a3", "a4", "a5", "a6"}, "\t\t\r", "a", "$ a\na1  a3  a5\na2  a4  a6\n$ a\n|", "columns"},
		{[]string{"é1", "è2"}, "\t\t\r", "", "$\né1  è2\n$\n|", "no split characters"},
	} {
		names = tc.names
		out, line, err := edit(t, e, 14, tc.input)
		if line != tc.want || err != nil || out.String() != tc.screen {
			t.Errorf("%s: %q, %v, screen\n%s\nwant\n%s", tc.title, line, err, out, tc.screen)
		}
	}
	names = nil
	for i := range 250 {
		names = append(names, fmt.Sprintf("n%03d", i))
	}
	if out, _, _ := edit(t, e, 14, "\t\t\r"); !strings.Contains(out.String(), "n199\n... and 50") {
		t.Errorf("long list:\n%s", out)
	}
	names = []string{"a\x1b[2J\n", "a\u202eb"}
	if out, _, _ := edit(t, e, 14, "\t\t\r"); !strings.Contains(out.String(), "a^[[2J\na\ufffdb") {
		t.Errorf("unsafe names:\n%s", out)
	}
}

func FuzzEdit(f *testing.F) {
	f.Add("abc\x1b[D\x0b\x19\x1b[A\x12a\x12\x7f\t\t\x1bb\r", uint8(10))
	f.Add("界🏳️‍🌈é\x1b\r\x1b[A\x1b[3~\x17", uint8(3))
	f.Fuzz(func(t *testing.T, input string, width uint8) {
		e := &Editor{History: []string{"one two", "a\nb\nc", "\xff\u202e\t界"}, Complete: func(line string, pos int) (int, []string) {
			return max(0, pos-1), []string{line[max(0, pos-1):pos] + "x", line[max(0, pos-1):pos] + "xy"}
		}}
		_, _, _ = edit(t, e, int(width%40)+4, input)
	})
}
