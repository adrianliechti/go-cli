package markdown

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// angle parses an autolink or an HTML tag.
func (p *inlineParser) angle() {
	rest := p.text[p.pos:]
	// An autolink has no other brackets, so do not look for its end past those.
	if end := 1 + strings.IndexAny(rest[1:], "<> \n"); end > 0 && rest[end] == '>' {
		text := rest[1:end]
		switch {
		case isURI(text):
			p.add(autolink(text, text))
			p.pos += end + 1
			return
		case isEmail(text):
			p.add(autolink(text, "mailto:"+text))
			p.pos += end + 1
			return
		}
	}
	n := p.htmlTag(rest)
	if n == 0 {
		p.addText("<")
		p.pos++
		return
	}
	p.add(&Node{Kind: HTML, Text: rest[:n]})
	p.pos += n
}

func isURI(s string) bool {
	scheme, rest, ok := strings.Cut(s, ":")
	if !ok || len(scheme) < 2 || len(scheme) > 32 || !isAlpha(scheme[0]) {
		return false
	}
	for i := range len(scheme) {
		if c := scheme[i]; !isAlpha(c) && !isDigit(c) && c != '+' && c != '.' && c != '-' {
			return false
		}
	}
	return !strings.ContainsFunc(rest, func(r rune) bool { return r <= ' ' || r == '<' })
}

func isEmail(s string) bool {
	user, domain, ok := strings.Cut(s, "@")
	if !ok || user == "" {
		return false
	}
	for i := range len(user) {
		if c := user[i]; !isAlpha(c) && !isDigit(c) && strings.IndexByte(".!#$%&'*+/=?^_`{|}~-", c) < 0 {
			return false
		}
	}
	for label := range strings.SplitSeq(domain, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := range len(label) {
			if c := label[i]; !isAlpha(c) && !isDigit(c) && c != '-' {
				return false
			}
		}
	}
	return true
}

// bareURL measures a URL without angle brackets at the current position.
func (p *inlineParser) bareURL() int {
	rest := p.text[p.pos:]
	if c := rest[0]; c != 'h' && c != 'w' && c != 'f' {
		return 0
	}
	prefix := ""
	for _, s := range []string{"https://", "http://", "ftp://", "www."} {
		if strings.HasPrefix(rest, s) {
			prefix = s
		}
	}
	if prefix == "" {
		return 0
	}
	if before, n := utf8.DecodeLastRuneInString(p.text[:p.pos]); n > 0 && (unicode.IsLetter(before) || unicode.IsDigit(before)) {
		return 0
	}

	end := len(prefix)
	for end < len(rest) {
		r, n := utf8.DecodeRuneInString(rest[end:])
		// Scripts without word spaces continue right after a URL.
		if r <= ' ' || strings.ContainsRune("<>\"`|\\*", r) || r > 0x7f && (r >= 0x2e80 || !unicode.IsLetter(r)) {
			break
		}
		if r == ']' && p.brackets != nil {
			break
		}
		end += n
	}
	// Punctuation at the end belongs to the sentence.
	for end > len(prefix) {
		c := rest[end-1]
		if c == ')' && strings.Count(rest[:end], ")") <= strings.Count(rest[:end], "(") ||
			c == ']' && strings.Count(rest[:end], "]") <= strings.Count(rest[:end], "[") ||
			strings.IndexByte("?!.,:;*_~'\")]", c) < 0 {
			break
		}
		end--
	}
	host := rest[len(prefix):end]
	if host == "" || !isAlpha(host[0]) && !isDigit(host[0]) && host[0] != '[' && host[0] < 0x80 ||
		prefix == "www." && !strings.Contains(host, ".") {
		return 0
	}
	return end
}

// htmlTag measures a tag, comment, instruction, declaration or CDATA section.
func (p *inlineParser) htmlTag(s string) int {
	switch {
	case strings.HasPrefix(s, "<!-->"):
		return len("<!-->")
	case strings.HasPrefix(s, "<!--->"):
		return len("<!--->")
	case strings.HasPrefix(s, "<!--"):
		return p.until(s, 4, "-->")
	case strings.HasPrefix(s, "<?"):
		return p.until(s, 2, "?>")
	case strings.HasPrefix(s, "<![CDATA["):
		return p.until(s, 9, "]]>")
	case len(s) > 2 && s[1] == '!' && isAlpha(s[2]):
		return p.until(s, 2, ">")
	}
	return tag(s)
}

func (p *inlineParser) until(s string, from int, end string) int {
	if p.missing[end] {
		return 0
	}
	i := strings.Index(s[from:], end)
	if i < 0 {
		if p.missing == nil {
			p.missing = map[string]bool{}
		}
		p.missing[end] = true
		return 0
	}
	return from + i + len(end)
}

// tag measures an opening or closing HTML tag.
func tag(s string) int {
	i := 1
	closing := strings.HasPrefix(s, "</")
	if closing {
		i++
	}
	if i >= len(s) || !isAlpha(s[i]) {
		return 0
	}
	for i < len(s) && (isAlpha(s[i]) || isDigit(s[i]) || s[i] == '-') {
		i++
	}
	for {
		gap := spaces(s[i:])
		i += gap
		if i == len(s) {
			return 0
		}
		if s[i] == '>' {
			return i + 1
		}
		if closing {
			return 0
		}
		if strings.HasPrefix(s[i:], "/>") {
			return i + 2
		}
		if gap == 0 || !isAlpha(s[i]) && s[i] != '_' && s[i] != ':' {
			return 0
		}
		for i < len(s) && (isAlpha(s[i]) || isDigit(s[i]) || strings.IndexByte("_:.-", s[i]) >= 0) {
			i++
		}
		value := i + spaces(s[i:])
		if value == len(s) || s[value] != '=' {
			continue
		}
		value++
		value += spaces(s[value:])
		if value == len(s) {
			return 0
		}
		if quote := s[value]; quote == '"' || quote == '\'' {
			end := strings.IndexByte(s[value+1:], quote)
			if end < 0 {
				return 0
			}
			i = value + end + 2
			continue
		}
		end := strings.IndexAny(s[value:], " \t\n\"'=<>`")
		if end <= 0 {
			return 0
		}
		i = value + end
	}
}

const blockTags = " address article aside base basefont blockquote body caption center col colgroup dd details dialog dir div dl dt fieldset figcaption figure footer form frame frameset h1 h2 h3 h4 h5 h6 head header hr html iframe legend li link main menu menuitem nav noframes ol optgroup option p param search section summary table tbody td tfoot th thead title tr track ul "

const rawTags = " script pre textarea style "

// htmlBlockStart returns the kind of HTML block that begins with s, numbered
// as in the CommonMark specification, or 0 for none.
func htmlBlockStart(s string) int {
	switch {
	case strings.HasPrefix(s, "<!--"):
		return 2
	case strings.HasPrefix(s, "<?"):
		return 3
	case strings.HasPrefix(s, "<![CDATA["):
		return 5
	case len(s) > 2 && s[1] == '!' && isAlpha(s[2]):
		return 4
	}
	name := strings.TrimPrefix(s[1:], "/")
	end := 0
	for end < len(name) && (isAlpha(name[end]) || isDigit(name[end])) {
		end++
	}
	after := name[end:]
	name = " " + strings.ToLower(name[:end]) + " "
	if end > 0 && (after == "" || isSpace(after[0]) || after[0] == '>') {
		if s[1] != '/' && strings.Contains(rawTags, name) {
			return 1
		}
		if strings.Contains(blockTags, name) {
			return 6
		}
	}
	if end > 0 && strings.HasPrefix(after, "/>") && strings.Contains(blockTags, name) {
		return 6
	}
	if n := tag(s); n > 0 && strings.Trim(s[n:], " \t") == "" {
		return 7
	}
	return 0
}

func htmlBlockEnds(kind int, line string) bool {
	switch kind {
	case 1:
		line = strings.ToLower(line)
		for name := range strings.FieldsSeq(rawTags) {
			if strings.Contains(line, "</"+name+">") {
				return true
			}
		}
	case 2:
		return strings.Contains(line, "-->")
	case 3:
		return strings.Contains(line, "?>")
	case 4:
		return strings.Contains(line, ">")
	case 5:
		return strings.Contains(line, "]]>")
	}
	return false
}
