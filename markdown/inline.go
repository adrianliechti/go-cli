package markdown

import (
	"html"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type reference struct {
	destination string
	title       string
}

// span is an inline node in a sibling list. Delimiters stay in the list as
// text until a closer turns the nodes between them into one element.
type span struct {
	node       *Node
	prev, next *span
}

type delimiter struct {
	span       *span
	char       byte
	count      int // characters left
	original   int
	canOpen    bool
	canClose   bool
	prev, next *delimiter
}

type bracket struct {
	span     *span
	start    int // offset of the label's "["
	image    bool
	inactive bool // an earlier link opener, because links cannot nest
	nested   bool // another bracket follows, so the label is not a reference
	delims   *delimiter
	prev     *bracket
}

type inlineParser struct {
	text     string
	pos      int
	refs     map[string]reference
	notes    map[string]bool // labels of footnotes
	head     span            // sentinel before the first span
	tail     *span
	delims   *delimiter
	brackets *bracket

	// Terminators and backtick runs that do not occur in the rest of the
	// text. Without them, repeated openers would search it again each time.
	missing map[string]bool
	ticks   map[int]int
}

func (p *blockParser) inlines(text string) []*Node {
	in := &inlineParser{text: strings.Trim(text, " \t\n"), refs: p.refs, notes: p.footnotes}
	in.tail = &in.head
	for in.pos < len(in.text) {
		in.parse()
	}
	in.emphasis(nil)
	return collect(in.head.next)
}

func (p *inlineParser) add(node *Node) *span {
	s := &span{node: node, prev: p.tail}
	p.tail.next = s
	p.tail = s
	return s
}

func (p *inlineParser) addText(text string) *span {
	return p.add(&Node{Kind: Text, Text: text})
}

func (p *inlineParser) remove(s *span) {
	s.prev.next = s.next
	if s.next != nil {
		s.next.prev = s.prev
	} else {
		p.tail = s.prev
	}
}

// wrap moves the spans after open and before end into a new node.
func (p *inlineParser) wrap(open, end *span, node *Node) {
	if end != nil {
		end.prev.next = nil
	}
	node.Children = collect(open.next)
	s := &span{node: node, prev: open, next: end}
	open.next = s
	if end != nil {
		end.prev = s
	} else {
		p.tail = s
	}
}

// collect returns the nodes of a sibling list and joins adjacent text.
func collect(s *span) []*Node {
	var nodes []*Node
	for s != nil {
		if s.node.Kind != Text {
			nodes = append(nodes, s.node)
			s = s.next
			continue
		}
		var parts []string
		for ; s != nil && s.node.Kind == Text; s = s.next {
			parts = append(parts, s.node.Text)
		}
		if text := strings.Join(parts, ""); text != "" {
			nodes = append(nodes, &Node{Kind: Text, Text: text})
		}
	}
	return nodes
}

func (p *inlineParser) parse() {
	switch c := p.text[p.pos]; c {
	case '\n':
		p.lineBreak()
	case '$':
		if !p.inlineMath() {
			n := run(p.text[p.pos:], '$')
			p.addText(p.text[p.pos : p.pos+n])
			p.pos += n
		}
	case '\\':
		if strings.HasPrefix(p.text[p.pos:], `\(`) && p.inlineMath() {
			return
		}
		p.pos++
		switch {
		case p.pos < len(p.text) && p.text[p.pos] == '\n':
			p.add(&Node{Kind: HardBreak})
			p.pos++
			p.skip(" \t")
		case p.pos < len(p.text) && isPunct(p.text[p.pos]):
			p.addText(p.text[p.pos : p.pos+1])
			p.pos++
		default:
			p.addText(`\`)
		}
	case '`':
		p.code()
	case '*', '_', '~':
		p.delimiter(c)
	case '[':
		if n := footnoteLabel(p.text[p.pos:]); n > 0 && p.notes[p.text[p.pos+2:p.pos+n-1]] {
			p.add(&Node{Kind: FootnoteRef, Text: p.text[p.pos+2 : p.pos+n-1]})
			p.pos += n
			return
		}
		p.open(false)
	case '!':
		if strings.HasPrefix(p.text[p.pos:], "![") {
			p.open(true)
		} else {
			p.addText("!")
			p.pos++
		}
	case ']':
		p.closeBracket()
	case '<':
		p.angle()
	case '&':
		if text, n := entity(p.text[p.pos:]); n > 0 {
			p.addText(text)
			p.pos += n
		} else {
			p.addText("&")
			p.pos++
		}
	default:
		p.plain()
	}
}

// plain takes text up to the next special character or bare URL.
func (p *inlineParser) plain() {
	start := p.pos
	for p.pos < len(p.text) {
		c := p.text[p.pos]
		if strings.IndexByte("\n\\`*_~[]!<&$", c) >= 0 {
			break
		}
		if n := p.bareURL(); n > 0 {
			if p.pos > start {
				p.addText(p.text[start:p.pos])
			}
			url := p.text[p.pos : p.pos+n]
			destination := url
			if c == 'w' {
				destination = "http://" + url
			}
			p.add(autolink(url, destination))
			p.pos += n
			return
		}
		p.pos++
	}
	p.addText(p.text[start:p.pos])
}

func autolink(text, destination string) *Node {
	return &Node{Kind: Link, Destination: destination, Auto: true, Children: []*Node{{Kind: Text, Text: text}}}
}

func (p *inlineParser) lineBreak() {
	kind := SoftBreak
	if p.tail != &p.head && p.tail.node.Kind == Text {
		text := p.tail.node.Text
		if strings.HasSuffix(text, "  ") {
			kind = HardBreak
		}
		p.tail.node.Text = strings.TrimRight(text, " ")
	}
	p.add(&Node{Kind: kind})
	p.pos++
	p.skip(" \t")
}

func (p *inlineParser) skip(chars string) {
	for p.pos < len(p.text) && strings.IndexByte(chars, p.text[p.pos]) >= 0 {
		p.pos++
	}
}

func (p *inlineParser) code() {
	n := run(p.text[p.pos:], '`')
	p.pos += n
	if p.ticks == nil {
		// Remember where the last run of each length begins.
		p.ticks = map[int]int{}
		for i := p.pos; i < len(p.text); {
			if length := run(p.text[i:], '`'); length > 0 {
				p.ticks[length] = i
				i += length
			} else {
				i++
			}
		}
	}
	if p.ticks[n] < p.pos {
		p.addText(p.text[p.pos-n : p.pos])
		return
	}
	end := p.pos
	for {
		end += strings.IndexByte(p.text[end:], '`')
		length := run(p.text[end:], '`')
		if length == n {
			break
		}
		end += length
	}
	code := strings.ReplaceAll(p.text[p.pos:end], "\n", " ")
	if len(code) > 2 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.Trim(code, " ") != "" {
		code = code[1 : len(code)-1]
	}
	p.add(&Node{Kind: Code, Text: code})
	p.pos = end + n
}

func (p *inlineParser) delimiter(c byte) {
	n := run(p.text[p.pos:], c)
	before, _ := utf8.DecodeLastRuneInString(p.text[:p.pos])
	after, _ := utf8.DecodeRuneInString(p.text[p.pos+n:])
	if p.pos == 0 {
		before = '\n'
	}
	if p.pos+n == len(p.text) {
		after = '\n'
	}
	spaceBefore, spaceAfter := unicode.IsSpace(before), unicode.IsSpace(after)
	punctBefore := unicode.IsPunct(before) || unicode.IsSymbol(before)
	punctAfter := unicode.IsPunct(after) || unicode.IsSymbol(after)
	left := !spaceAfter && (!punctAfter || spaceBefore || punctBefore)
	right := !spaceBefore && (!punctBefore || spaceAfter || punctAfter)

	s := p.addText(p.text[p.pos : p.pos+n])
	p.pos += n
	if c == '~' && (n > 2 || n == 1 && unicode.IsDigit(before) && unicode.IsDigit(after)) { // 5~10 is a range
		return
	}
	d := &delimiter{span: s, char: c, count: n, original: n, canOpen: left, canClose: right, prev: p.delims}
	if c == '_' {
		d.canOpen = left && (!right || punctBefore)
		d.canClose = right && (!left || punctAfter)
	}
	if d.prev != nil {
		d.prev.next = d
	}
	p.delims = d
}

func (p *inlineParser) drop(d *delimiter) {
	if d.prev != nil {
		d.prev.next = d.next
	}
	if d.next != nil {
		d.next.prev = d.prev
	} else {
		p.delims = d.prev
	}
}

// matches reports whether d opens the emphasis that closer ends.
func (d *delimiter) matches(closer *delimiter) bool {
	if d.char != closer.char || !d.canOpen {
		return false
	}
	if d.char == '~' {
		return d.count == closer.count
	}
	// Runs that open and close match only if their lengths do not add up to
	// a multiple of three, unless both already are one.
	return !(closer.canOpen || d.canClose) || closer.original%3 == 0 || (d.original+closer.original)%3 != 0
}

// emphasis resolves the delimiters above bottom.
func (p *inlineParser) emphasis(bottom *delimiter) {
	// No opener for this kind of closer exists at or below the entry.
	type key struct {
		char    byte
		canOpen bool
		length  int
	}
	searched := map[key]*delimiter{}

	closer := p.delims
	for closer != nil && closer.prev != bottom {
		closer = closer.prev
	}
	for closer != nil {
		if !closer.canClose {
			closer = closer.next
			continue
		}
		k := key{closer.char, closer.canOpen, closer.original % 3}
		limit, limited := searched[k]
		opener := closer.prev
		for opener != bottom && !(limited && opener == limit) && !opener.matches(closer) {
			opener = opener.prev
		}
		if opener == bottom || limited && opener == limit {
			searched[k] = closer.prev
			next := closer.next
			if !closer.canOpen {
				p.drop(closer)
			}
			closer = next
			continue
		}

		use, kind := 1, Emphasis
		if opener.count >= 2 && closer.count >= 2 {
			use, kind = 2, Strong
		}
		if closer.char == '~' {
			use, kind = closer.count, Strike
		}
		for d := closer.prev; d != opener; d = d.prev {
			p.drop(d)
		}
		p.wrap(opener.span, closer.span, &Node{Kind: kind})
		for _, d := range []*delimiter{opener, closer} {
			d.count -= use
			d.span.node.Text = d.span.node.Text[use:]
			if d.count == 0 {
				p.remove(d.span)
				p.drop(d)
			}
		}
		if closer.count == 0 {
			closer = closer.next
		}
	}
	for p.delims != bottom {
		p.drop(p.delims)
	}
}

func (p *inlineParser) open(image bool) {
	if p.brackets != nil {
		p.brackets.nested = true
	}
	n := 1
	if image {
		n = 2
	}
	p.brackets = &bracket{
		span:   p.addText(p.text[p.pos : p.pos+n]),
		start:  p.pos + n - 1,
		image:  image,
		delims: p.delims,
		prev:   p.brackets,
	}
	p.pos += n
}

func (p *inlineParser) closeBracket() {
	p.pos++
	b := p.brackets
	if b == nil {
		p.addText("]")
		return
	}
	p.brackets = b.prev
	var ref reference
	var n int
	if !b.inactive {
		ref, n = p.target(b)
	}
	if n < 0 || b.inactive {
		p.addText("]")
		return
	}
	p.pos += n

	kind := Link
	if b.image {
		kind = Image
	}
	p.emphasis(b.delims)
	node := &Node{Kind: kind, Destination: ref.destination, Title: ref.title}
	p.wrap(b.span, nil, node)
	p.remove(b.span)
	if b.image {
		return
	}
	// The destination of this link wins over a URL in its text.
	unlink(node)
	for b = b.prev; b != nil && !b.inactive; b = b.prev {
		b.inactive = !b.image
	}
}

func unlink(n *Node) {
	for i, child := range n.Children {
		if child.Kind == Link {
			n.Children[i] = child.Children[0]
		} else if child.Kind != Image {
			unlink(child)
		}
	}
}

// target reads what follows the "]" of a link: a destination in
// parentheses, a label, or nothing if the text itself is a label. It returns
// the length, or -1 if the brackets are plain text.
func (p *inlineParser) target(b *bracket) (reference, int) {
	rest := p.text[p.pos:]
	if strings.HasPrefix(rest, "(") {
		if ref, n := inlineTarget(rest); n > 0 {
			return ref, n
		}
	}
	n := linkLabel(rest)
	label := ""
	if n > 2 {
		label = rest[:n]
	} else if !b.nested {
		label = p.text[b.start:p.pos]
	}
	if len(label) > 2 && len(p.refs) > 0 {
		if ref, ok := p.refs[normalize(label)]; ok {
			return ref, n
		}
	}
	return reference{}, -1
}

// inlineTarget reads "(destination "title")".
func inlineTarget(s string) (reference, int) {
	i := 1 + spaces(s[1:])
	destination, n := linkDestination(s[i:])
	if n < 0 {
		return reference{}, 0
	}
	i += n
	title := ""
	if gap := spaces(s[i:]); gap > 0 {
		i += gap
		if title, n = linkTitle(s[i:]); n > 0 {
			i += n
			i += spaces(s[i:])
		}
	}
	if i == len(s) || s[i] != ')' {
		return reference{}, 0
	}
	return reference{destination, title}, i + 1
}

// spaces measures white space, including line breaks.
func spaces(s string) int {
	return len(s) - len(strings.TrimLeft(s, " \t\n"))
}

// linkDestination returns the length of the destination, or -1 for none.
func linkDestination(s string) (string, int) {
	if strings.HasPrefix(s, "<") {
		for i := 1; i < len(s); i++ {
			switch s[i] {
			case '\\':
				i++
			case '>':
				return unescapeDestination(s[1:i]), i + 1
			case '<', '\n':
				return "", -1
			}
		}
		return "", -1
	}
	depth, i := 0, 0
	for ; i < len(s) && s[i] > ' ' && s[i] != 0x7f; i++ {
		if s[i] == '\\' && i+1 < len(s) && isPunct(s[i+1]) {
			i++
		} else if s[i] == '(' {
			// A limit keeps repeated openers from reading the text again.
			if depth++; depth > 32 {
				return "", -1
			}
		} else if s[i] == ')' {
			if depth == 0 {
				break
			}
			depth--
		}
	}
	if depth > 0 || i == 0 && (s == "" || s[0] != ')') {
		return "", -1
	}
	return unescapeDestination(s[:i]), i
}

// linkTitle returns the length of a quoted title, or 0 for none.
func linkTitle(s string) (string, int) {
	if s == "" || strings.IndexByte(`"'(`, s[0]) < 0 {
		return "", 0
	}
	end := s[0]
	if end == '(' {
		end = ')'
	}
	for i := 1; i < len(s); i++ {
		switch {
		case s[i] == '\\':
			i++
		case s[i] == end:
			return unescape(s[1:i]), i + 1
		case s[i] == '(' && end == ')':
			return "", 0
		}
	}
	return "", 0
}

// linkLabel measures "[label]", or returns 0 for none.
func linkLabel(s string) int {
	if !strings.HasPrefix(s, "[") {
		return 0
	}
	for i := 1; i < len(s) && i <= 1000; i++ {
		switch s[i] {
		case '\\':
			i++
		case '[':
			return 0
		case ']':
			return i + 1
		}
	}
	return 0
}

// normalize folds the case and white space of a bracketed label.
func normalize(label string) string {
	label = strings.Join(strings.Fields(label[1:len(label)-1]), " ")
	return strings.ReplaceAll(strings.ToLower(strings.ToUpper(label)), "ß", "ss")
}

// parseReference reads a link definition and returns its length.
func parseReference(s string, refs map[string]reference) int {
	n := linkLabel(s)
	if n == 0 || n == len(s) || s[n] != ':' {
		return 0
	}
	label := normalize(s[:n])
	i := n + 1
	i += spaces(s[i:])
	destination, n := linkDestination(s[i:])
	if n < 0 || label == "" || i == len(s) {
		return 0
	}
	i += n

	end := lineEnd(s[i:])
	title := ""
	if gap := spaces(s[i:]); gap > 0 {
		if text, n := linkTitle(s[i+gap:]); n > 0 {
			// Text after the title makes it part of the next paragraph.
			if rest := lineEnd(s[i+gap+n:]); rest >= 0 {
				title, end = text, gap+n+rest
			}
		}
	}
	if end < 0 {
		return 0
	}
	if _, exists := refs[label]; !exists {
		refs[label] = reference{destination, title}
	}
	return i + end
}

// lineEnd returns the length of the line if only white space is left, or -1.
func lineEnd(s string) int {
	line, _, found := strings.Cut(s, "\n")
	if strings.Trim(line, " \t") != "" {
		return -1
	}
	if found {
		return len(line) + 1
	}
	return len(line)
}

// unescapeDestination keeps the backslashes of a Windows path, unlike
// CommonMark, which turns C:\Users\me\.config into C:\Users\me.config.
func unescapeDestination(s string) string {
	if len(s) > 3 && isAlpha(s[0]) && s[1:3] == `:\` {
		return strings.ReplaceAll(s, `\\`, `\`)
	}
	return unescape(s)
}

// unescape resolves backslash escapes and entities.
func unescape(s string) string {
	if !strings.ContainsAny(s, `\&`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '\\' && i+1 < len(s) && isPunct(s[i+1]) {
			b.WriteByte(s[i+1])
			i += 2
		} else if text, n := entity(s[i:]); n > 0 {
			b.WriteString(text)
			i += n
		} else {
			b.WriteByte(s[i])
			i++
		}
	}
	return b.String()
}

// entity decodes a character reference at the start of s.
func entity(s string) (string, int) {
	if len(s) < 3 || s[0] != '&' {
		return "", 0
	}
	end := strings.IndexByte(s[:min(len(s), 34)], ';')
	if end < 2 {
		return "", 0
	}
	name := s[1:end]
	if name[0] != '#' {
		// UnescapeString also resolves a known prefix, which leaves the ";".
		text := html.UnescapeString(s[:end+1])
		if text == s[:end+1] || len(text) > 1 && strings.HasSuffix(text, ";") {
			return "", 0
		}
		return text, end + 1
	}
	digits, base, limit := name[1:], 10, 7
	if digits != "" && digits[0]|0x20 == 'x' {
		digits, base, limit = digits[1:], 16, 6
	}
	n, err := strconv.ParseUint(digits, base, 32)
	if err != nil || len(digits) > limit {
		return "", 0
	}
	if n == 0 || !utf8.ValidRune(rune(n)) {
		n = utf8.RuneError
	}
	return string(rune(n)), end + 1
}

func isPunct(c byte) bool {
	return c > ' ' && c < 0x7f && !isDigit(c) && !isAlpha(c)
}
