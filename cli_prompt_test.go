package cli

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/adrianliechti/go-cli/internal/keys"
	"github.com/adrianliechti/go-cli/termtext"
)

func TestPromptTextInsertion(t *testing.T) {
	lines, i := insertText([]string{"start", "last"}, 0, " here\n👩🏾‍💻\n\n")
	if i != 3 || !slices.Equal(lines, []string{"start here", "👩🏾‍💻", "", "", "last"}) {
		t.Fatalf("lines = %q, current = %d", lines, i)
	}
	if got := singleLine("a\r\nb\rc\nd\te"); got != "a b c d e" {
		t.Errorf("single line = %q", got)
	}
}

func TestPromptViewport(t *testing.T) {
	for _, tt := range []struct{ total, cursor, offset, rows, start, end int }{
		{0, -1, 4, 1, 0, 0}, {10, 0, 9, 4, 0, 4}, {20, 14, 0, 3, 12, 15}, {4, 2, 5, 3, 1, 4},
		{10, 6, 5, 4, 5, 9}, {4, 1, 0, 0, 1, 2},
	} {
		start, end := window(tt.total, tt.cursor, tt.offset, tt.rows)
		if start != tt.start || end != tt.end {
			t.Errorf("window(%+v) = %d..%d", tt, start, end)
		}
	}
	for n, want := range map[int]string{0: "", 1: "…", 2: "…!", 3: "…!", 4: "…👩🏾‍💻!", 5: "ae\u0301👩🏾‍💻!"} {
		if got := tailText("ae\u0301👩🏾‍💻!", n); got != want {
			t.Errorf("width %d: got %q, want %q", n, got, want)
		}
	}
}

func scriptedPrompt(input string) (*prompt, *strings.Builder) {
	out := new(strings.Builder)
	return &prompt{keys: keys.NewReader(strings.NewReader(input)), out: out, width: 40, height: 6}, out
}

func pasted(text string) string { return "\x1b[200~" + text + "\x1b[201~" }

func TestInputAndConfirmPaste(t *testing.T) {
	p, out := scriptedPrompt(pasted("first\r\nsecond\t👨‍👩‍👧‍👦") + "\x7f!\r" + pasted("y\r") + "n")
	answer, err := p.input("Name", "unknown")
	if err != nil || answer != "first second !" {
		t.Fatalf("input = %q, %v", answer, err)
	}
	// Use a new prompt with the same underlying input to check typeahead.
	next := &prompt{keys: p.keys, out: out, width: 40, height: 6}
	if answer, err := next.confirm("Proceed", true); err != nil || answer {
		t.Fatalf("pasted y confirmed: %t, %v", answer, err)
	}
	if !strings.Contains(termtext.Strip(out.String()), "Proceed  no") {
		t.Fatal("missing confirmation summary")
	}
	for _, tc := range []struct {
		in   string
		want bool
	}{{"y", true}, {"Y", true}, {"N", false}, {"\r", true}} {
		p, _ := scriptedPrompt(tc.in)
		if got, err := p.confirm("Proceed", true); err != nil || got != tc.want {
			t.Errorf("confirm %q = %v, %v", tc.in, got, err)
		}
	}
	p, _ = scriptedPrompt("reset\x15\r")
	if got, err := p.input("Name", "unknown"); err != nil || got != "unknown" {
		t.Errorf("default = %q, %v", got, err)
	}
}

func TestTextPasteAndEditing(t *testing.T) {
	p, out := scriptedPrompt("\x1b[A" + pasted("first\r\nsecond\tline\x04\x03\rthird👩🏽‍💻") + "\x7f\r\x7f\x1b[B!\x04")
	s, err := p.text("Message", "title: \nfooter")
	if err != nil || s != "title: first\nsecond\tline\nthird\nfooter!" {
		t.Errorf("text = %q, %v", s, err)
	}
	if strings.Count(out.String(), escHideCursor) != 1 || !strings.HasSuffix(out.String(), escShowCursor) {
		t.Error("cursor visibility not restored")
	}
	// Pasting a large block must not redraw each character or scroll away
	// the rows that will be erased on the next key.
	large := strings.Repeat(strings.Repeat("東京", 80)+"\n", 200)
	p, out = scriptedPrompt(pasted(large) + "\x04")
	p.width, p.height = 24, 4
	if s, err := p.text("Message", ""); err != nil || s != large {
		t.Errorf("pasted %d bytes, expected %d, err=%v", len(s), len(large), err)
	}
	if n := strings.Count(out.String(), "\r\n"); n > 2+4+2 {
		t.Errorf("unexpected redraw count: %d lines", n)
	}
	for line := range strings.SplitSeq(termtext.Strip(out.String()), "\r\n") {
		if termtext.Width(line) > p.width {
			t.Errorf("line wraps: %q", line)
		}
	}
}

func TestPromptsAbortOrLoseInput(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want error
	}{{"\x03", ErrUserAborted}, {"", io.EOF}, {"\x1b[200~yes\r", io.ErrUnexpectedEOF}} {
		for _, run := range []func(*prompt) error{
			func(p *prompt) error { _, err := p.input("Name", ""); return err },
			func(p *prompt) error { _, err := p.confirm("Ok?", true); return err },
			func(p *prompt) error { _, err := p.text("Message", ""); return err },
			func(p *prompt) error {
				_, err := newPickerState(stringPicker("Pick", []string{"a"}), true).run(p)
				return err
			},
		} {
			p, out := scriptedPrompt(tc.in)
			if err := run(p); err != tc.want || strings.Count(out.String(), escHideCursor) != strings.Count(out.String(), escShowCursor) {
				t.Errorf("%q: got error %v, want %v, rendered %q", tc.in, err, tc.want, out)
			}
		}
	}
}

func TestFileNavigationAndFilter(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("data", 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{".secret.json", "not-matched.txt", "z.json", "A.json", "data/☕️.JSON"} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	entries := fileEntries(dir, []string{".json"})
	var names []string
	for _, entry := range entries {
		names = append(names, entry.name)
	}
	if !slices.Equal(names, []string{"..", "data", "A.json", "z.json"}) {
		t.Fatalf("entries: %q", names)
	}
	p, out := scriptedPrompt("dat\x1b[C\x1b[D\x1b[B\r" + pasted("☕️\n") + "\r")
	got, err := p.file("Config", []string{".json"})
	if err != nil || got != filepath.Join(dir, "data", "☕️.JSON") || strings.Contains(out.String(), ".secret") {
		t.Errorf("file = %q, %v", got, err)
	}
}
