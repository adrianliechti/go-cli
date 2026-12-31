package highlight

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// language describes what the scanner looks for. Lists are separated by
// spaces.
type language struct {
	names string // the name, aliases and file extensions

	comments string // openings of line comments
	block    string // opening and closing of block comments
	quotes   string // openings of strings that end with their line
	multi    string // openings of strings that can span lines
	raw      string // the same, but without escapes

	keywords  string
	types     string
	constants string
	letters   string         // characters in words besides letters, digits and "_"
	sigils    map[byte]Class // classes of words after a character such as "$"

	fold      bool // words ignore case
	capitals  bool // capitalized words are types
	spaced    bool // a line comment follows a space
	keyed     bool // a string or word before ":" is a property
	regex     bool // /patterns/
	jsx       bool // <Tags> among expressions
	lifetimes bool // 'names without a closing quote
	commands  bool // the first word of a statement is a command

	line func(*scanner) bool // handles the start of a line if it can
	scan func(*scanner)      // replaces the scanner for words

	once  sync.Once
	words map[string]Class
}

func (l *language) word(text string) Class {
	l.once.Do(func() {
		l.words = map[string]Class{}
		for class, list := range map[Class]string{Keyword: l.keywords, Type: l.types, Constant: l.constants} {
			for word := range strings.FieldsSeq(list) {
				l.words[word] = class
			}
		}
	})
	if l.fold {
		text = strings.ToLower(text)
	}
	return l.words[text]
}

type scanner struct {
	*language
	code   string
	pos    int
	end    int
	tokens []Token

	value   bool   // an operand came last, so "/" divides and "<" compares
	command bool   // a shell command comes next
	declare Class  // the class of the next word, after a word such as "func"
	depth   int    // nested expressions
	heredoc string // the line that ends the text after this one
}

// run scans up to the end with another language.
func (s *scanner) run(l *language) {
	outer := s.language
	s.language = l
	s.value, s.command, s.declare, s.heredoc = false, true, Plain, ""
	if l.scan != nil {
		l.scan(s)
	} else {
		s.scanWords(false)
	}
	s.language = outer
}

// embed runs another language over the next n bytes.
func (s *scanner) embed(n int, l *language) {
	outer := s.end
	s.end = s.pos + n
	s.run(l)
	s.end = outer
}

func (s *scanner) rest() string           { return s.code[s.pos:s.end] }
func (s *scanner) has(prefix string) bool { return strings.HasPrefix(s.rest(), prefix) }

// before returns the previous byte, or a line break at the start.
func (s *scanner) before() byte {
	if s.pos == 0 {
		return '\n'
	}
	return s.code[s.pos-1]
}

// emit adds the next n bytes, joined to a previous token of the same class.
func (s *scanner) emit(class Class, n int) {
	if n <= 0 {
		return
	}
	start := s.pos
	s.pos += n
	if last := len(s.tokens) - 1; last >= 0 && s.tokens[last].Class == class {
		start -= len(s.tokens[last].Text)
		s.tokens[last].Text = s.code[start:s.pos]
		return
	}
	s.tokens = append(s.tokens, Token{class, s.code[start:s.pos]})
}

// scanWords scans to the end or, inside braces, to the closing one.
func (s *scanner) scanWords(braces bool) {
	depth := 0
	for s.pos < s.end {
		if s.before() == '\n' {
			s.emit(Plain, leading(s.rest(), " \t"))
			if s.pos == s.end || s.line != nil && s.line(s) {
				continue
			}
		}
		c := s.code[s.pos]
		switch {
		case c == ' ' || c == '\t':
			s.emit(Plain, 1)
		case c == '\n':
			s.command, s.declare = true, Plain
			s.emit(Plain, 1)
		case s.comment() || s.quoted() || s.sigil() || s.number() || s.name():
		case s.regex && c == '/' && s.pattern():
		case s.jsx && c == '<' && !s.value && s.element():
		default:
			if c == '{' {
				depth++
			} else if c == '}' {
				if braces && depth == 0 {
					return
				}
				depth--
			}
			s.value = c == ')' || c == ']' || c == '}'
			s.command = strings.IndexByte("|&;({", c) >= 0
			s.declare = Plain
			s.emit(Plain, 1)
		}
	}
}

func (s *scanner) comment() bool {
	if open, end, ok := strings.Cut(s.block, " "); ok && s.has(open) {
		n := len(open)
		if i := strings.Index(s.rest()[n:], end); i >= 0 {
			s.emit(Comment, n+i+len(end))
		} else {
			s.emit(Comment, s.end-s.pos)
		}
		return true
	}
	if s.spaced && !isSpace(s.before()) {
		return false
	}
	if s.opening(s.comments) == "" {
		return false
	}
	s.emit(Comment, lineLength(s.rest()))
	return true
}

// opening returns the entry of a list that the rest of the code starts with.
func (s *scanner) opening(list string) string {
	for list != "" {
		var open string
		open, list, _ = strings.Cut(list, " ")
		if s.has(open) {
			return open
		}
	}
	return ""
}

func (s *scanner) quoted() bool {
	raw, multi := true, true
	open := s.opening(s.raw)
	if open == "" {
		raw = false
		open = s.opening(s.multi)
	}
	if open == "" {
		multi = false
		open = s.opening(s.quotes)
	}
	if open == "" {
		return false
	}
	s.value, s.command, s.declare = true, false, Plain
	if s.lifetimes && open == "'" && !isRune(s.rest()) {
		n := 1 + wordLength(s.rest()[1:], "")
		s.emit(Meta, n)
		return true
	}

	end := closing(open)
	for i := len(open); s.pos+i < s.end; i++ {
		rest := s.rest()[i:]
		switch {
		case strings.HasPrefix(rest, end):
			s.emit(s.stringClass(i+len(end)), i+len(end))
			return true
		case rest[0] == '\\' && !raw:
			i++
		case rest[0] == '\n' && !multi:
			s.emit(String, i)
			return true
		case s.regex && open == "`" && strings.HasPrefix(rest, "${"):
			s.emit(String, i)
			s.emit(Plain, 1)
			s.expression()
			s.value = true
			i = -1
		}
	}
	// The closing quote is still to come.
	s.emit(String, s.end-s.pos)
	return true
}

// expression scans code in braces, which can hold more strings and tags.
func (s *scanner) expression() {
	s.emit(Plain, 1)
	if s.depth == 100 {
		return // a stack overflow would end the program
	}
	s.depth++
	s.value = false
	s.scanWords(true)
	s.depth--
	s.emit(Plain, min(1, s.end-s.pos))
}

// stringClass tells keys from values in a string of n bytes.
func (s *scanner) stringClass(n int) Class {
	if s.keyed && strings.HasPrefix(strings.TrimLeft(s.rest()[n:], " \t"), ":") {
		return Property
	}
	return String
}

// closing mirrors an opening without its prefix: r#" ends with "#.
func closing(open string) string {
	open = strings.TrimLeft(open, "@$rR")
	end := []byte(open)
	for i, c := range []byte(open) {
		if c == '[' {
			c = ']'
		}
		end[len(end)-1-i] = c
	}
	return string(end)
}

// isRune tells a character literal from a lifetime.
func isRune(s string) bool {
	if strings.HasPrefix(s, `'\`) {
		return true
	}
	_, n := utf8.DecodeRuneInString(s[1:])
	return strings.HasPrefix(s[1+n:], "'")
}

func (s *scanner) sigil() bool {
	class := s.sigils[s.code[s.pos]]
	if class == Plain {
		return false
	}
	if c := s.before(); isWord(rune(c)) || c == s.code[s.pos] {
		return false
	}
	n := 1 + wordLength(s.rest()[1:], "")
	if s.has("${") {
		n = through(s.rest(), "}")
	}
	if n == 1 {
		return false
	}
	s.value, s.command = true, false
	s.emit(class, n)
	return true
}

func (s *scanner) number() bool {
	rest := s.rest()
	digit := func(i int) bool { return i < len(rest) && isDigit(rest[i]) }
	if !digit(0) && !(rest[0] == '.' && digit(1) && !s.value && s.before() != '.') {
		return false
	}
	n := 1
	for n < len(rest) {
		c := rest[n]
		exponent := (c == '+' || c == '-') && rest[n-1]|0x20 == 'e' && !strings.HasPrefix(rest, "0x")
		if !isWord(rune(c)) && !((c == '.' || c == '\'' || exponent) && digit(n+1)) {
			break
		}
		n++
	}
	if s.commands && wordLength(rest, s.letters) > n {
		return false // such as 10.0.0.1/24
	}
	s.value, s.command, s.declare = true, false, Plain
	s.emit(Number, n)
	return true
}

// declarations give the class of the name that follows a keyword.
var declarations = map[string]Class{
	"func": Function, "fn": Function, "fun": Function, "def": Function, "function": Function,
	"type": Type, "class": Type, "struct": Type, "interface": Type, "enum": Type, "trait": Type,
	"protocol": Type, "extension": Type, "record": Type, "union": Type, "message": Type,
}

func (s *scanner) name() bool {
	n := wordLength(s.rest(), s.letters)
	if n == 0 {
		return false
	}
	text := s.rest()[:n]
	after := strings.TrimLeft(s.rest()[n:], " \t")
	member := s.before() == '.'
	class := s.word(text)
	declared, command := s.declare, s.command
	s.value, s.declare, s.command = true, Plain, false

	switch {
	case s.commands:
		switch {
		case strings.HasPrefix(s.rest()[n:], "=") && text[0] != '-':
			class = Variable
		case class == Keyword && (command || text == "in"):
			s.command = strings.Contains(" if then else elif while until do time exec ", " "+text+" ")
		case command:
			class = Function
		default:
			class = Plain
		}
	case s.keyed && !member && strings.HasPrefix(after, ":"):
		class = Property
	case class != Plain && !member:
		s.value = class != Keyword
		if class == Keyword {
			s.declare = declarations[text]
		}
	case declared != Plain:
		class = declared
	case strings.HasPrefix(after, "("):
		class = Function
	case s.capitals && isCapitalized(text):
		class = Type
	default:
		class = Plain
	}
	s.emit(class, n)
	return true
}

// isCapitalized excludes names such as MAX_SIZE.
func isCapitalized(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsUpper(r) && (len(s) == 1 || strings.ToUpper(s) != s)
}

// pattern scans a regular expression literal.
func (s *scanner) pattern() bool {
	if s.value {
		return false
	}
	rest := s.rest()
	class := false
	for i := 1; i < len(rest) && rest[i] != '\n'; i++ {
		switch rest[i] {
		case '\\':
			i++
		case '[':
			class = true
		case ']':
			class = false
		case '/':
			if !class {
				s.emit(String, i+1+wordLength(rest[i+1:], ""))
				s.value = true
				return true
			}
		}
	}
	return false
}

// wordLength measures the word at the start of s.
func wordLength(s, letters string) int {
	for i, r := range s {
		if !isWord(r) && (r > 0x7f || strings.IndexByte(letters, byte(r)) < 0) {
			return i
		}
	}
	return len(s)
}

func isWord(r rune) bool {
	if r < utf8.RuneSelf {
		return r|0x20 >= 'a' && r|0x20 <= 'z' || r >= '0' && r <= '9' || r == '_'
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' }

// leading counts the bytes at the start of s that are in chars.
func leading(s, chars string) int { return len(s) - len(strings.TrimLeft(s, chars)) }

func lineLength(s string) int {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return i
	}
	return len(s)
}
