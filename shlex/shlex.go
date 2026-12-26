// Package shlex quotes and splits arguments using Unix shell syntax.
// It does not expand variables or globs, process comments, or run commands.
package shlex

import (
	"bufio"
	"errors"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrNoClosing = errors.New("shlex: unclosed quotation")
	ErrNoEscaped = errors.New("shlex: missing character after escape")
)

// Quote returns s as a single literal word for a POSIX shell. Shell arguments
// cannot contain NUL. Pass arguments directly to exec.Command when no shell
// is involved.
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Join quotes each argument for a POSIX shell and joins them with spaces.
// Split(Join(args), true) recovers the original UTF-8 arguments.
func Join(args []string) string {
	var b strings.Builder
	for i, arg := range args {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(Quote(arg))
	}
	return b.String()
}

// Split separates words at unquoted Unicode whitespace. In POSIX mode,
// quotes are removed, adjacent fragments form one word, and even an empty
// quoted argument is retained. Outside quotes a backslash escapes the next
// character. Inside double quotes it can escape a double quote, backslash,
// dollar sign or backtick. In either case backslash-newline joins lines.
//
// With posix false, a quote at the start of a word groups text through the
// closing quote. Both quotes and all backslashes are kept. Neither mode
// parses cmd.exe or PowerShell scripts.
//
// On error the result may include a partial word. Check err before using it.
func Split(s string, posix bool) ([]string, error) {
	return NewLexerString(s, posix, true).Split()
}

// Tokenizer defines the character classes used by a Lexer.
type Tokenizer interface {
	IsWord(rune) bool
	IsWhitespace(rune) bool
	IsQuote(rune) bool
	IsEscape(rune) bool
	IsEscapedQuote(rune) bool // whether escapes are active inside this quote
}

// DefaultTokenizer recognizes single and double quotes and backslash escapes.
// Embed it to override individual character classes.
type DefaultTokenizer struct{}

func (DefaultTokenizer) IsWord(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r)
}
func (DefaultTokenizer) IsWhitespace(r rune) bool   { return unicode.IsSpace(r) }
func (DefaultTokenizer) IsQuote(r rune) bool        { return r == '\'' || r == '"' }
func (DefaultTokenizer) IsEscape(r rune) bool       { return r == '\\' }
func (DefaultTokenizer) IsEscapedQuote(r rune) bool { return r == '"' }

// Lexer splits a stream of UTF-8 text.
type Lexer struct {
	input           io.RuneReader
	tokenizer       Tokenizer
	posix           bool
	whitespaceSplit bool
}

// NewLexer reads from r using the quoting rules of [Split]. With
// whitespaceSplit false, unquoted punctuation forms individual tokens.
func NewLexer(r io.Reader, posix, whitespaceSplit bool) *Lexer {
	input, ok := r.(io.RuneReader)
	if !ok {
		input = bufio.NewReader(r)
	}
	return &Lexer{input, DefaultTokenizer{}, posix, whitespaceSplit}
}

// NewLexerString is like [NewLexer] for a string.
func NewLexerString(s string, posix, whitespaceSplit bool) *Lexer {
	return NewLexer(strings.NewReader(s), posix, whitespaceSplit)
}

// SetTokenizer replaces the character classes used by the lexer.
func (l *Lexer) SetTokenizer(t Tokenizer) { l.tokenizer = t }

// Split consumes the remaining input. On error it also returns the words
// read so far, including any unfinished word.
func (l *Lexer) Split() ([]string, error) {
	t := l.tokenizer
	words := make([]string, 0)
	var word strings.Builder
	var quote, escape rune
	started := false // Opening quotes start a word even if its length stays zero.
	emit := func() {
		if started {
			words = append(words, word.String())
			word.Reset()
			started = false
		}
	}

	for {
		r, size, err := l.input.ReadRune()
		if err != nil {
			emit()
			switch {
			case err != io.EOF:
				return words, err
			case escape != 0:
				return words, ErrNoEscaped
			case quote != 0:
				return words, ErrNoClosing
			}
			return words, nil
		}
		if r == utf8.RuneError && size == 1 {
			emit()
			return words, errors.New("shlex: invalid UTF-8")
		}

		switch {
		case escape != 0:
			if r == '\n' {
				escape = 0
				continue // A line continuation alone doesn't start a word.
			}
			if quote != 0 && r != quote && r != escape && r != '$' && r != '`' {
				word.WriteRune(escape)
			}
			escape = 0
		case quote != 0 && r == quote:
			quote = 0
			if !l.posix {
				word.WriteRune(r)
				emit()
			}
			continue
		case l.posix && t.IsEscape(r) && (quote == 0 || t.IsEscapedQuote(quote)):
			escape = r
			continue
		case quote != 0:
			// Literal text inside quotes.
		case t.IsWhitespace(r):
			emit()
			continue
		case t.IsQuote(r) && (l.posix || !started):
			quote = r
			started = true
			if l.posix {
				continue
			}
		case !l.whitespaceSplit && !t.IsWord(r) && !t.IsQuote(r):
			emit()
			words = append(words, string(r))
			continue
		}
		word.WriteRune(r)
		started = true
	}
}
