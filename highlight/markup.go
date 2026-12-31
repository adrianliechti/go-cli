package highlight

import "strings"

// scanHTML scans markup with embedded scripts and styles.
func scanHTML(s *scanner) {
	for s.pos < s.end {
		if s.comment() {
			continue
		}
		if s.has("<!") || s.has("<?") {
			s.emit(Meta, through(s.rest(), ">"))
			continue
		}
		name, depth := s.tag()
		switch name = strings.ToLower(name); {
		case name == "":
			s.emit(Plain, 1+until(s.rest()[1:], "<"))
		case depth == 1 && name == "script":
			s.embed(until(s.rest(), "</script"), find("js"))
		case depth == 1 && name == "style":
			s.embed(until(s.rest(), "</style"), find("css"))
		}
	}
}

// tag scans <name attribute="value"> and returns the change in nesting: 1
// for an opening tag, -1 for a closing one and 0 for an empty one. The name
// is empty if there is no tag.
func (s *scanner) tag() (name string, depth int) {
	rest := s.rest()
	n, depth := 1, 1
	if strings.HasPrefix(rest, "</") {
		n, depth = 2, -1
	}
	length := wordLength(rest[n:], "-.:")
	name = rest[:n+length]
	if rest[0] != '<' || length == 0 && !s.jsx || length > 0 && isDigit(rest[n]) {
		return "", 0
	}
	s.emit(Tag, len(name))
	name = strings.TrimLeft(name, "</") + " "
	for s.pos < s.end {
		c := s.code[s.pos]
		switch {
		case c == '>':
			s.emit(Tag, 1)
			return name[:len(name)-1], depth
		case s.has("/>"):
			s.emit(Tag, 2)
			return name[:len(name)-1], 0
		case c == '"' || c == '\'':
			s.emit(String, 1+through(s.rest()[1:], string(c)))
		case c == '{' && s.jsx:
			s.expression()
		default:
			if n := wordLength(s.rest(), "-:@.#*"); n > 0 {
				s.emit(Property, n)
			} else {
				s.emit(Plain, 1)
			}
		}
	}
	return name[:len(name)-1], depth
}

// element scans JSX up to the end of the outermost tag.
func (s *scanner) element() bool {
	rest := s.rest()
	name := wordLength(rest[1:], "")
	after := strings.TrimLeft(rest[1+name:], " ")
	if name == 0 && !s.has("<>") || strings.HasPrefix(after, ",") || strings.HasPrefix(after, "extends ") {
		return false // such as the parameters of a generic function
	}
	for depth := 0; s.pos < s.end; {
		switch s.code[s.pos] {
		case '<':
			_, change := s.tag()
			depth += change
			if depth <= 0 {
				s.value = true
				return true
			}
		case '{':
			s.expression()
		default:
			s.emit(Plain, max(1, untilAny(s.rest(), "<{")))
		}
	}
	return true
}

// scanCSS tells selectors from properties by what ends them.
func scanCSS(s *scanner) {
	for s.pos < s.end {
		c := s.code[s.pos]
		if s.comment() || s.quoted() {
			continue
		}
		switch {
		case c == '@':
			s.emit(Keyword, 1+wordLength(s.rest()[1:], "-"))
			s.values("{;")
		case c == '$' || s.has("--"):
			s.emit(Variable, 1+wordLength(s.rest()[1:], "-"))
			s.values(";}")
		case isSpace(c) || c == '{' || c == '}' || c == ';':
			s.emit(Plain, 1)
		default:
			rest := s.rest()[:min(1000, s.end-s.pos)]
			end := untilAny(rest, "{};")
			if end == len(rest) {
				end = lineLength(rest)
			}
			colon := strings.IndexByte(rest[:end], ':')
			if colon < 0 || strings.HasPrefix(rest[end:], "{") {
				s.emit(Tag, max(1, len(strings.TrimRight(rest[:end], " \t\n"))))
				continue
			}
			s.emit(Property, colon)
			s.values(";}")
		}
	}
}

// values scans the right side of a declaration.
func (s *scanner) values(end string) {
	for s.pos < s.end {
		rest := s.rest()
		c := rest[0]
		n := wordLength(rest, "-")
		switch {
		case strings.IndexByte(end, c) >= 0:
			return
		case s.comment() || s.quoted():
		case c == '#' && wordLength(rest[1:], "") > 0:
			s.emit(Number, 1+wordLength(rest[1:], ""))
		case c == '$' || strings.HasPrefix(rest, "--"):
			s.emit(Variable, 1+wordLength(rest[1:], "-"))
		case s.number():
		case n > 0 && strings.HasPrefix(rest[n:], "("):
			s.emit(Function, n)
		default:
			s.emit(Plain, max(1, n))
		}
	}
}

// yamlLine scans a line up to a quoted or bracketed value. Other values run
// to the end of the line and can contain any character.
func yamlLine(s *scanner) bool {
	start := s.pos
	line := s.rest()[:lineLength(s.rest())]
	if strings.HasPrefix(line, "---") || strings.HasPrefix(line, "...") {
		s.emit(Meta, len(line))
		return true
	}
	column := s.pos - strings.LastIndexByte(s.code[:s.pos], '\n') - 1
	for strings.HasPrefix(line, "- ") {
		n := 1 + leading(line[1:], " ")
		s.emit(Plain, n)
		column += n
		line = line[n:]
	}
	if key := strings.Index(line+" ", ": "); key > 0 && strings.IndexByte("#{[&*!", line[0]) < 0 {
		s.emit(Property, key)
		n := 1 + leading(line[key+1:], " ")
		s.emit(Plain, n)
		line = line[key+n:]
	}
	if line == "" || strings.IndexByte("#{}[],&*!'\"", line[0]) >= 0 {
		return s.pos > start
	}
	if line[0] != '|' && line[0] != '>' {
		value, _, _ := strings.Cut(line, " #")
		value = strings.TrimRight(value, " \t")
		class := s.word(value)
		if isDigit(value[0]) && strings.Trim(value, "0123456789._") == "" {
			class = Number
		}
		s.emit(class, len(value))
		return true
	}

	// A block of text lasts as long as its lines are indented further.
	s.emit(Meta, len(line))
	n := 0
	for text := range strings.Lines(s.rest()) {
		if strings.TrimSpace(text) != "" && leading(text, " ") <= column {
			break
		}
		n += len(text)
	}
	s.emit(String, len(strings.TrimRight(s.rest()[:n], "\n")))
	return true
}

// iniLine scans "[section]" and "key = value".
func iniLine(s *scanner) bool {
	line := s.rest()[:lineLength(s.rest())]
	if strings.HasPrefix(line, "[") {
		if end := strings.LastIndexByte(line, ']'); end > 0 && s.before() == '\n' {
			s.emit(Heading, end+1)
			return true
		}
		return false
	}
	key, _, found := strings.Cut(line, "=")
	key = strings.TrimSpace(key)
	if !found || key == "" || strings.ContainsAny(key, "#;{") {
		return false
	}
	s.emit(Property, len(key))
	return true
}

func scanMarkdown(s *scanner) {
	for s.pos < s.end {
		s.emit(Plain, leading(s.rest(), " \t\n"))
		if s.pos == s.end {
			return
		}
		rest := s.rest()
		line := rest[:lineLength(rest)]
		switch {
		case strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~"):
			s.emit(Meta, len(line))
			info := strings.Trim(line, "`~ ")
			body := until(s.rest(), "\n"+line[:3])
			if l := find(info); l != nil {
				s.embed(body, l)
			} else {
				s.emit(Plain, body)
			}
			s.emit(Plain, min(1, s.end-s.pos))
			s.emit(Meta, lineLength(s.rest()))
			continue
		case line[0] == '#':
			s.emit(Heading, len(line))
			continue
		case line[0] == '>':
			s.emit(Comment, len(line))
			continue
		}
		if n := marker(line); n > 0 {
			s.emit(Keyword, n)
		}
		for end := s.pos + lineLength(s.rest()); s.pos < end; {
			rest := s.code[s.pos:end]
			switch rest[0] {
			case '`':
				s.emit(String, 1+through(rest[1:], "`"))
			case '[':
				text := through(rest, "]")
				s.emit(Property, text)
				if strings.HasPrefix(rest[text:], "(") {
					s.emit(String, through(rest[text:], ")"))
				}
			default:
				s.emit(Plain, max(1, untilAny(rest, "`[")))
			}
		}
	}
}

// marker measures the bullet or number of a list item.
func marker(line string) int {
	n := leading(line, "0123456789")
	if n == 0 && strings.IndexByte("-*+", line[0]) >= 0 || n > 0 && strings.HasPrefix(line[n:], ".") {
		n++
		if strings.HasPrefix(line[n:], " ") {
			return n
		}
	}
	return 0
}

func scanDiff(s *scanner) {
	for s.pos < s.end {
		n := lineLength(s.rest())
		line := s.rest()[:n]
		class := Plain
		switch {
		case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") ||
			strings.HasPrefix(line, "diff ") || strings.HasPrefix(line, "index "):
			class = Heading
		case strings.HasPrefix(line, "@@"):
			class = Meta
		case strings.HasPrefix(line, "+"):
			class = Inserted
		case strings.HasPrefix(line, "-"):
			class = Deleted
		}
		s.emit(class, n)
		s.emit(Plain, min(1, s.end-s.pos))
	}
}

// scanConsole scans commands after a prompt and leaves their output plain.
func scanConsole(s *scanner) {
	for s.pos < s.end {
		n := lineLength(s.rest())
		if s.has("$ ") || s.has("% ") || s.has("> ") {
			s.emit(Meta, 2)
			s.embed(n-2, find("sh"))
		} else {
			s.emit(Plain, n)
		}
		s.emit(Plain, min(1, s.end-s.pos))
	}
}

// until returns the offset of the next text, or the length without one.
func until(s, text string) int {
	if i := strings.Index(s, text); i >= 0 {
		return i
	}
	return len(s)
}

// untilAny is until for any of several characters.
func untilAny(s, chars string) int {
	if i := strings.IndexAny(s, chars); i >= 0 {
		return i
	}
	return len(s)
}

// through is until with the text itself.
func through(s, text string) int {
	return min(len(s), until(s, text)+len(text))
}
