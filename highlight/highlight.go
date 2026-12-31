// Package highlight colors source code for a terminal.
//
// It recognizes the vocabulary and literals of common languages in a single
// pass. It does not parse them, so it also copes with excerpts and with code
// that is still arriving.
package highlight

import "strings"

// Class is the role of a token.
type Class uint8

const (
	Plain Class = iota
	Comment
	Keyword
	Type
	Function
	String
	Number
	Constant
	Variable
	Property
	Tag
	Meta
	Heading
	Inserted
	Deleted
)

// Token is a piece of source code. The tokens of a text add up to it.
type Token struct {
	Class Class
	Text  string
}

// Theme maps classes to SGR sequences such as ansi.Fg(color). Classes
// without an entry keep the terminal's own style.
type Theme map[Class]string

// DefaultTheme uses the terminal's own palette, so it suits light and dark
// backgrounds.
var DefaultTheme = Theme{
	Comment:  "\x1b[90m",
	Keyword:  "\x1b[34m",
	Type:     "\x1b[33m",
	Function: "\x1b[36m",
	String:   "\x1b[32m",
	Number:   "\x1b[35m",
	Constant: "\x1b[35m",
	Variable: "\x1b[36m",
	Property: "\x1b[36m",
	Tag:      "\x1b[34m",
	Meta:     "\x1b[35m",
	Heading:  "\x1b[1m",
	Inserted: "\x1b[32m",
	Deleted:  "\x1b[31m",
}

// Supported reports whether a language is known by this name, alias or file
// extension.
func Supported(language string) bool {
	return find(language) != nil
}

// Tokenize splits code into tokens. Unknown languages give a single plain
// token.
func Tokenize(code, language string) []Token {
	l := find(language)
	if l == nil {
		return []Token{{Text: code}}
	}
	s := &scanner{code: code, end: len(code)}
	s.run(l)
	return s.tokens
}

// Render styles code. No style extends over a line break, so each line can
// be printed on its own.
func Render(code, language string, theme Theme) string {
	var out strings.Builder
	for _, token := range Tokenize(code, language) {
		style := theme[token.Class]
		if style == "" {
			out.WriteString(token.Text)
			continue
		}
		for line := range strings.Lines(token.Text) {
			text := strings.TrimSuffix(line, "\n")
			if text != "" {
				out.WriteString(style + text + "\x1b[0m")
			}
			out.WriteString(line[len(text):])
		}
	}
	return out.String()
}
