package cli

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

func keys(t *testing.T, reads ...string) []got {
	t.Helper()
	in := chunks{}
	for _, r := range reads {
		in = append(in, []byte(r))
	}
	reader := newKeyReader(&in)
	var out []got
	for {
		event, err := reader.read()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, got{event.key, event.char})
	}
}

func TestReadKeyKeepsEveryKeyOfAReadOrPaste(t *testing.T) {
	want := []got{{keyUnknown, 'a'}, {keyUnknown, 'b'}, {keySpace, ' '}, {keyUnknown, 'c'}, {keyEnter, '\n'}}
	if out := keys(t, "ab c\r"); !slices.Equal(out, want) {
		t.Fatalf("one read: %v", out)
	}
	if out := keys(t, "a", "b", " ", "c", "\r"); !slices.Equal(out, want) {
		t.Fatalf("separate reads: %v", out)
	}
}

func TestReadKeyParsesSequencesBetweenCharacters(t *testing.T) {
	out := keys(t, "x\x1b[Ay\x1bOB\x1b[3~\x1b[1;5C\x1b[13;2u\x7f\b")
	want := []got{
		{keyUnknown, 'x'}, {keyUp, 0}, {keyUnknown, 'y'}, {keyDown, 0}, {keyDelete, 0},
		{keyRight, 0}, {keyShiftEnter, '\n'}, {keyBackspace, 0}, {keyBackspace, 0},
	}
	if !slices.Equal(out, want) {
		t.Fatalf("got %v", out)
	}
}

func TestReadKeyJoinsSplitCharactersAndSequences(t *testing.T) {
	// "ü" is two bytes and "→" three; both, and an arrow key, arrive split.
	out := keys(t, "\xc3", "\xbc\xe2\x86", "\x92", "\x1b[", "D")
	want := []got{{keyUnknown, 'ü'}, {keyUnknown, '→'}, {keyLeft, 0}}
	if !slices.Equal(out, want) {
		t.Fatalf("got %v", out)
	}
}

func TestReadKeyTreatsALoneEscapeAsTheEscapeKey(t *testing.T) {
	out := keys(t, "\x1b", "q")
	want := []got{{keyEscape, 0}, {keyUnknown, 'q'}}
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
		reader := newKeyReader(input)
		for _, want := range []keyEvent{
			{char: 'x'},
			{key: keyPaste, paste: "a\nb\nc\n\t~界"},
			{key: keyEnter, char: '\n'},
		} {
			if got, err := reader.read(); got != want || err != nil {
				t.Fatalf("read = %+v, %v, want %+v", got, err, want)
			}
		}
	}
}

func TestReadKeyLongAndIncompletePaste(t *testing.T) {
	s := strings.Repeat("🏳️‍🌈", 3000)
	reader := newKeyReader(strings.NewReader("\x1b[200~" + s + "\x1b[201~\x1b[200~y\r"))
	got, err := reader.read()
	if err != nil || got.key != keyPaste || got.paste != s {
		t.Fatalf("long paste = %d bytes, %v", len(got.paste), err)
	}
	if got, err := reader.read(); err != io.ErrUnexpectedEOF || got.paste != "" {
		t.Fatalf("incomplete paste = %+v, %v", got, err)
	}
}

func TestReadKeyPageAndEscape(t *testing.T) {
	gotKeys := keys(t, "\x1b[5~\x1b[6~\x1b")
	if want := []got{{keyPageUp, 0}, {keyPageDown, 0}, {keyEscape, 0}}; !slices.Equal(gotKeys, want) {
		t.Fatalf("got %v", gotKeys)
	}
}
