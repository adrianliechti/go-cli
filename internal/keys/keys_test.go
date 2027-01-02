package keys

import (
	"io"
	"slices"
	"strings"
	"testing"
)

// chunks returns its byte slices one Read at a time, as a terminal would.
type chunks [][]byte

func (c *chunks) Read(p []byte) (int, error) {
	if len(*c) == 0 {
		return 0, io.EOF
	}
	n := copy(p, (*c)[0])
	if n == len((*c)[0]) {
		*c = (*c)[1:]
	} else {
		(*c)[0] = (*c)[0][n:]
	}
	return n, nil
}

type got struct {
	key  int
	char rune
}

func read(t *testing.T, reads ...string) []got {
	t.Helper()
	in := chunks{}
	for _, r := range reads {
		in = append(in, []byte(r))
	}
	reader := NewReader(&in)
	var out []got
	for {
		event, err := reader.Read()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, got{event.Key, event.Char})
	}
}

func TestReadKeyKeepsEveryKeyOfAReadOrPaste(t *testing.T) {
	want := []got{{Rune, 'a'}, {Rune, 'b'}, {Space, ' '}, {Rune, 'c'}, {Enter, '\n'}}
	if out := read(t, "ab c\r"); !slices.Equal(out, want) {
		t.Fatalf("one read: %v", out)
	}
	if out := read(t, "a", "b", " ", "c", "\r"); !slices.Equal(out, want) {
		t.Fatalf("separate reads: %v", out)
	}
}

func TestReadKeyParsesSequencesBetweenCharacters(t *testing.T) {
	out := read(t, "x\x1b[Ay\x1bOB\x1b[3~\x1b[1;5C\x1b[13;2u\x7f\b")
	want := []got{
		{Rune, 'x'}, {Up, 0}, {Rune, 'y'}, {Down, 0}, {Delete, 0},
		{Right, 0}, {ShiftEnter, '\n'}, {Backspace, 0}, {Backspace, 0},
	}
	if !slices.Equal(out, want) {
		t.Fatalf("got %v", out)
	}
}

func TestReadKeyJoinsSplitCharactersAndSequences(t *testing.T) {
	// "ü" is two bytes and "→" three; both, and an arrow key, arrive split.
	out := read(t, "\xc3", "\xbc\xe2\x86", "\x92", "\x1b[", "D")
	want := []got{{Rune, 'ü'}, {Rune, '→'}, {Left, 0}}
	if !slices.Equal(out, want) {
		t.Fatalf("got %v", out)
	}
}

func TestReadKeyTreatsALoneEscapeAsTheEscapeKey(t *testing.T) {
	out := read(t, "\x1b", "q")
	want := []got{{Escape, 0}, {Rune, 'q'}}
	if !slices.Equal(out, want) {
		t.Fatalf("got %v", out)
	}
}

func TestReadKeyBracketedPaste(t *testing.T) {
	const data = "x\x1b[200~a\r\nb\rc\n\t~\x03\x04\x15\x1b[31m界\x1b[0m\x1b[201~\r"
	var split chunks
	for i := range len(data) {
		split = append(split, []byte{data[i]})
	}
	for _, input := range []io.Reader{strings.NewReader(data), &split} {
		reader := NewReader(input)
		for _, want := range []Event{
			{Char: 'x'},
			{Key: Paste, Paste: "a\nb\nc\n\t~界"},
			{Key: Enter, Char: '\n'},
		} {
			if got, err := reader.Read(); got != want || err != nil {
				t.Fatalf("read = %+v, %v, want %+v", got, err, want)
			}
		}
	}
}

func TestReadKeyLongAndIncompletePaste(t *testing.T) {
	s := strings.Repeat("🏳️‍🌈", 3000)
	reader := NewReader(strings.NewReader("\x1b[200~" + s + "\x1b[201~\x1b[200~y\r"))
	got, err := reader.Read()
	if err != nil || got.Key != Paste || got.Paste != s {
		t.Fatalf("long paste = %d bytes, %v", len(got.Paste), err)
	}
	if got, err := reader.Read(); err != io.ErrUnexpectedEOF || got.Paste != "" {
		t.Fatalf("incomplete paste = %+v, %v", got, err)
	}
}

func TestReadKeyPageAndEscape(t *testing.T) {
	gotKeys := read(t, "\x1b[5~\x1b[6~\x1b")
	if want := []got{{PageUp, 0}, {PageDown, 0}, {Escape, 0}}; !slices.Equal(gotKeys, want) {
		t.Fatalf("got %v", gotKeys)
	}
}

func TestReadKeyModifiers(t *testing.T) {
	reader := NewReader(strings.NewReader("\x1b[C\x1b[1;2C\x1b[1;3C\x1b[1;5D\x01\x1a\x00"))
	for _, want := range []Event{
		{Key: Right}, {Key: Right}, {Key: Right, Mod: true}, {Key: Left, Mod: true}, {Key: CtrlA}, {Key: CtrlZ}, {Key: Unknown},
	} {
		if got, err := reader.Read(); got != want || err != nil {
			t.Fatalf("read = %+v, %v, want %+v", got, err, want)
		}
	}
}
