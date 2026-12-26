package shlex_test

import (
	"errors"
	"io"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"unicode/utf8"

	"github.com/adrianliechti/go-cli/shlex"
)

func TestSplit(t *testing.T) {
	for _, tc := range []struct {
		line  string
		posix bool
		want  []string
	}{
		{"", true, nil},
		{" \n\t\r　", true, nil},
		{`store --file '/path with spaces' --label="one two"`, true, []string{"store", "--file", "/path with spaces", "--label=one two"}},
		{`"C:\Program Files\Git\helper.exe" --file 'C:\Users\A B\keys'`, true, []string{`C:\Program Files\Git\helper.exe`, "--file", `C:\Users\A B\keys`}},
		{`/some\ path/git-credential-test '' "" word'' ''""`, true, []string{"/some path/git-credential-test", "", "", "word", ""}},
		{`''a"b c"'d' "e"f 'can'\''t'`, true, []string{"ab cd", "ef", "can't"}},
		{`'a\b' "a\b" "a\\b" "a\"b" a\ b \#`, true, []string{`a\b`, `a\b`, `a\b`, `a"b`, "a b", "#"}},
		{"\"\\$HOME \\`foo\\` \\q\"", true, []string{"$HOME `foo` \\q"}},
		{"\\\n a\\\nb \"c\\\nd\" 'e\\\nf' \\\n", true, []string{"ab", "cd", "e\\\nf"}},
		{"Zürich　東京\t'👩🏽‍💻 lab'\n\\　終", true, []string{"Zürich", "東京", "👩🏽‍💻 lab", "　終"}},
		{`echo $HOME $(id) *.go a;b | foo#bar # text`, true, []string{"echo", "$HOME", "$(id)", "*.go", "a;b", "|", "foo#bar", "#", "text"}},
		{`store "two words" 'dir name' a\ b`, false, []string{"store", `"two words"`, `'dir name'`, `a\`, "b"}},
		{`"a"b "c""d" don't "" '' end\`, false, []string{`"a"`, "b", `"c"`, `"d"`, "don't", `""`, "''", `end\`}},
	} {
		got, err := shlex.Split(tc.line, tc.posix)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("Split(%q, %v) = %q, %v, want %q", tc.line, tc.posix, got, err, tc.want)
		}
	}
}

func TestSplitError(t *testing.T) {
	for _, tc := range []struct {
		line string
		want error
	}{
		{`helper "secret`, shlex.ErrNoClosing},
		{`helper 'secret\`, shlex.ErrNoClosing},
		{`helper secret\`, shlex.ErrNoEscaped},
		{`helper "secret\`, shlex.ErrNoEscaped},
	} {
		_, err := shlex.Split(tc.line, true)
		if !errors.Is(err, tc.want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("Split(%q) error = %v, want %v", tc.line, err, tc.want)
		}
	}
	if _, err := shlex.Split("a\xffb", true); err == nil {
		t.Error("invalid UTF-8 silently changed an argument")
	}
}

type pathTokenizer struct{ shlex.DefaultTokenizer }

func (p pathTokenizer) IsWord(r rune) bool { return r == '/' || p.DefaultTokenizer.IsWord(r) }

func TestLexer(t *testing.T) {
	l := shlex.NewLexerString(`a/b=42, ''! "'quoted'"`, true, false)
	l.SetTokenizer(pathTokenizer{})
	got, err := l.Split()
	want := []string{"a/b", "=", "42", ",", "", "!", "'quoted'"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("Split() = %q, %v, want %q", got, err, want)
	}
	if more, err := l.Split(); err != nil || len(more) != 0 {
		t.Errorf("after EOF got %q, %v", more, err)
	}

	in := io.MultiReader(iotest.OneByteReader(strings.NewReader(`run "Zürich`)), iotest.ErrReader(io.ErrUnexpectedEOF))
	got, err = shlex.NewLexer(in, true, true).Split()
	if !errors.Is(err, io.ErrUnexpectedEOF) || !slices.Equal(got, []string{"run", "Zürich"}) {
		t.Errorf("reader error inside a quote: got %q, %v", got, err)
	}
}

func TestQuoteAndJoin(t *testing.T) {
	args := []string{"", "hello", "one two", "don't", "$HOME; *(x)", "a\nb", `C:\a\b`}
	want := `'' 'hello' 'one two' 'don'\''t' '$HOME; *(x)' 'a` + "\n" + `b' 'C:\a\b'`
	if got := shlex.Join(args); got != want {
		t.Fatalf("Join = %q, want %q", got, want)
	}
	if shlex.Join(nil) != "" || shlex.Quote("") != "''" {
		t.Error("expected no arguments and one empty argument to be distinct")
	}
	if got, err := shlex.Split(want, true); err != nil || !slices.Equal(got, args) {
		t.Fatalf("Split = %q, %v, want %q", got, err, args)
	}
}

func TestJoinInShell(t *testing.T) {
	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no POSIX shell available")
	}
	args := []string{"", "a\nb", "東京", "it's ours", `a\b`, "$HOME; *", "$(printf expanded)", "trailing "}
	cmd := exec.CommandContext(t.Context(), shell, "-c", `printf '%s\000' `+shlex.Join(args))
	got, err := cmd.Output()
	if want := strings.Join(args, "\x00") + "\x00"; err != nil || string(got) != want {
		t.Fatalf("shell printed %q, %v, want %q", got, err, want)
	}
}

func FuzzSplitQuotedWord(f *testing.F) {
	for _, s := range []string{"", "don't", "two words\n", `"x"\`, "東京"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if !utf8.ValidString(s) {
			t.Skip()
		}
		line := shlex.Join([]string{"before", s, "after"})
		got, err := shlex.Split(line, true)
		if err != nil || !slices.Equal(got, []string{"before", s, "after"}) {
			t.Fatalf("quoted %q: got %q, %v", s, got, err)
		}
	})
}
