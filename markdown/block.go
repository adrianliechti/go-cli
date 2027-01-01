package markdown

import (
	"slices"
	"strings"
)

// Parse reads a document. Every input is valid Markdown, including text that
// ends in the middle of a construct, such as a reply that is still arriving.
func Parse(source string) *Node {
	p := parseBlocks(source)
	return p.build(p.doc)[0]
}

// parseBlocks finds the structure of a document and its link definitions.
func parseBlocks(source string) *blockParser {
	doc := &block{node: &Node{Kind: Document}, open: true}
	p := &blockParser{doc: doc, tip: doc, refs: map[string]reference{}, footnotes: map[string]bool{}}

	source = strings.ReplaceAll(source, "\x00", "\ufffd")
	for p.start < len(source) {
		rest := source[p.start:]
		end := strings.IndexAny(rest, "\r\n")
		if end < 0 {
			end = len(rest)
		}
		p.addLine(rest[:end])
		if strings.HasPrefix(rest[end:], "\r\n") {
			end++
		}
		p.start += end + 1
	}
	for p.tip != nil {
		p.close(p.tip)
	}
	for i, b := range doc.children {
		end := len(source)
		if i+1 < len(doc.children) {
			end = doc.children[i+1].start
		}
		b.source = source[b.start:end]
	}
	return p
}

// block is a Node under construction.
type block struct {
	node     *Node
	parent   *block
	children []*block
	open     bool
	content  strings.Builder

	// A blank last line decides whether the surrounding list is tight.
	lastBlank bool
	checked   bool
	line      int
	start     int    // offset in the source
	source    string // of a top-level block, up to the next one

	marker marker
	fence  fence
	html   int    // the start condition of an HTML block, from 1 to 7
	math   string // the delimiter that ends a block of math
	done   bool   // the first line of the math is all of it
}

type marker struct {
	char    byte // the bullet, or the delimiter after a number
	start   int
	offset  int // indentation before the marker
	padding int // width of the marker and the spaces after it
}

type fence struct {
	char   byte
	length int
	offset int
}

func (b *block) lastChild() *block {
	if len(b.children) == 0 {
		return nil
	}
	return b.children[len(b.children)-1]
}

// leaf reports whether lines are added to the block as they are.
func (b *block) leaf() bool {
	return b.node.Kind == CodeBlock || b.node.Kind == HTMLBlock || b.node.Kind == MathBlock || b.node.Kind == Paragraph
}

func (b *block) accepts(kind Kind) bool {
	switch b.node.Kind {
	case Document, Quote, Item, Footnote:
		return kind != Item
	case List:
		return kind == Item
	}
	return false
}

type blockParser struct {
	doc  *block
	tip  *block // the deepest open block
	last *block // the deepest block that the current line continues
	refs map[string]reference

	footnotes map[string]bool // labels with a text

	text    string
	number  int
	start   int  // offset of the line in the source
	offset  int  // in bytes
	column  int  // in cells, with tab stops of four
	partial bool // a tab is only partly consumed

	next       int // offset of the first character that is not a space
	nextColumn int
	indent     int
	blank      bool
}

// indented reports an indentation that makes a line code.
func (p *blockParser) indented() bool { return p.indent >= 4 }

// rest is the line from its first character that is not a space.
func (p *blockParser) rest() string { return p.text[p.next:] }

func (p *blockParser) findNext() {
	column, i := p.column, p.offset
	for ; i < len(p.text); i++ {
		if p.text[i] == ' ' {
			column++
		} else if p.text[i] == '\t' {
			column += 4 - column%4
		} else {
			break
		}
	}
	p.next, p.nextColumn = i, column
	p.indent = column - p.column
	p.blank = i == len(p.text)
}

func (p *blockParser) skipSpace() {
	p.offset, p.column, p.partial = p.next, p.nextColumn, false
}

// advance moves by a number of characters, or of columns where a tab counts
// as the spaces it stands for.
func (p *blockParser) advance(count int, columns bool) {
	for count > 0 && p.offset < len(p.text) {
		if p.text[p.offset] != '\t' {
			p.partial = false
			p.offset++
			p.column++
			count--
			continue
		}
		width := 4 - p.column%4
		if !columns {
			p.partial = false
			p.column += width
			p.offset++
			count--
			continue
		}
		p.partial = width > count
		if p.partial {
			p.column += count
			return
		}
		p.column += width
		p.offset++
		count -= width
	}
}

func (p *blockParser) spaceAt(i int) bool {
	return i < len(p.text) && isSpace(p.text[i])
}

func (p *blockParser) appendLine() {
	if p.partial {
		p.offset++
		p.tip.content.WriteString("    "[p.column%4:])
	}
	p.tip.content.WriteString(p.text[p.offset:])
	p.tip.content.WriteByte('\n')
}

// open adds a block, closing blocks that cannot contain it.
func (p *blockParser) open(kind Kind) *block {
	p.closeUnmatched()
	for !p.tip.accepts(kind) {
		p.close(p.tip)
	}
	b := &block{node: &Node{Kind: kind}, parent: p.tip, open: true, line: p.number, start: p.start}
	p.tip.children = append(p.tip.children, b)
	p.tip, p.last = b, b
	return b
}

func (p *blockParser) closeUnmatched() {
	for p.tip != p.last {
		p.close(p.tip)
	}
}

func (p *blockParser) close(b *block) {
	b.open = false
	p.tip = b.parent
	switch b.node.Kind {
	case Paragraph:
		if p.takeReferences(b) {
			b.parent.children = b.parent.children[:len(b.parent.children)-1]
		}
	case CodeBlock:
		content := b.content.String()
		if b.fence.length > 0 {
			info, body, _ := strings.Cut(content, "\n")
			b.node.Info = unescape(strings.TrimSpace(info))
			b.node.Text = body
		} else {
			b.node.Text = trimBlankLines(content) + "\n"
		}
	case MathBlock:
		b.node.Text = strings.TrimSpace(b.content.String())
	case HTMLBlock:
		b.node.Text = trimBlankLines(b.content.String())
	case List:
		b.node.Tight = tight(b)
	}
}

// takeReferences removes link definitions from the start of a paragraph and
// reports whether nothing else is left.
func (p *blockParser) takeReferences(b *block) bool {
	content := b.content.String()
	rest := content
	for strings.HasPrefix(rest, "[") {
		n := parseReference(rest, p.refs)
		if n == 0 {
			break
		}
		rest = rest[n:]
	}
	if len(rest) < len(content) {
		b.content.Reset()
		b.content.WriteString(rest)
	}
	return strings.TrimSpace(rest) == ""
}

func tight(list *block) bool {
	for i, item := range list.children {
		last := i == len(list.children)-1
		if !last && item.endsBlank() {
			return false
		}
		for j, child := range item.children {
			if (!last || j < len(item.children)-1) && child.endsBlank() {
				return false
			}
		}
	}
	return true
}

func (b *block) endsBlank() bool {
	for b != nil {
		if b.lastBlank {
			return true
		}
		if b.checked || b.node.Kind != List && b.node.Kind != Item {
			break
		}
		b.checked = true
		b = b.lastChild()
	}
	return false
}

func (p *blockParser) addLine(text string) {
	p.text = text
	p.number++
	p.offset, p.column, p.partial = 0, 0, false

	// Find the open blocks that this line continues.
	b := p.doc
	for child := b.lastChild(); child != nil && child.open; child = b.lastChild() {
		p.findNext()
		matched, done := p.continues(child)
		if done {
			return
		}
		if !matched {
			break
		}
		b = child
	}
	p.last = b
	// A paragraph continues over lines that skip its container's marker.
	lazy := p.tip != b && p.tip.node.Kind == Paragraph

	// Then open new blocks, unless the line belongs to code or HTML.
	matchedLeaf := b.leaf() && b.node.Kind != Paragraph
	for !matchedLeaf {
		p.findNext()
		started, leaf := p.begin(b, lazy)
		if !started {
			p.skipSpace()
			break
		}
		b, matchedLeaf, lazy = p.tip, leaf, false
	}
	if lazy && !p.blank {
		p.appendLine()
		return
	}
	p.closeUnmatched()

	if last := b.lastChild(); p.blank && last != nil {
		last.lastBlank = true
	}
	// Quotes and fenced code own their blank lines, and an item may begin
	// with one.
	blank := p.blank && b.node.Kind != Quote &&
		!(b.node.Kind == CodeBlock && b.fence.length > 0) &&
		!(b.node.Kind == Item && len(b.children) == 0 && b.line == p.number)
	for parent := b; parent != nil; parent = parent.parent {
		parent.lastBlank = blank
	}

	switch {
	case b.leaf():
		p.appendLine()
		if b.node.Kind == HTMLBlock && htmlBlockEnds(b.html, p.text[min(p.offset, len(p.text)):]) {
			p.close(b)
		} else if b.done {
			p.close(b)
		}
	case p.offset < len(p.text) && !p.blank:
		p.open(Paragraph)
		p.skipSpace()
		p.appendLine()
	}
}

// continues matches the marker or indentation of an open block. It reports
// done if the line is fully consumed.
func (p *blockParser) continues(b *block) (matched, done bool) {
	switch b.node.Kind {
	case List:
		return true, false
	case Item:
		switch {
		case p.blank && len(b.children) == 0:
			return false, false
		case p.blank:
			p.skipSpace()
		case p.indent >= b.marker.offset+b.marker.padding:
			p.advance(b.marker.offset+b.marker.padding, true)
		default:
			return false, false
		}
		return true, false
	case Quote:
		return p.quoteMarker(), false
	case CodeBlock:
		if b.fence.length == 0 {
			switch {
			case p.indented():
				p.advance(4, true)
			case p.blank:
				p.skipSpace()
			default:
				return false, false
			}
			return true, false
		}
		if !p.indented() {
			n := run(p.rest(), b.fence.char)
			if n >= b.fence.length && strings.Trim(p.rest()[n:], " \t") == "" {
				p.last = b
				p.closeUnmatched()
				p.close(b)
				return true, true
			}
		}
		for i := b.fence.offset; i > 0 && p.spaceAt(p.offset); i-- {
			p.advance(1, true)
		}
		return true, false
	case Footnote:
		switch {
		case p.blank && len(b.children) == 0:
			return false, false
		case p.blank:
			p.skipSpace()
		case p.indented():
			p.advance(4, true)
		default:
			return false, false
		}
		return true, false
	case MathBlock:
		if body, ends := strings.CutSuffix(strings.TrimRight(p.text[p.offset:], " \t"), b.math); ends {
			b.content.WriteString(body)
			p.last = b
			p.closeUnmatched()
			p.close(b)
			return true, true
		}
		return true, false
	case HTMLBlock:
		return !p.blank || b.html < 6, false
	case Paragraph:
		return !p.blank, false
	}
	return false, false
}

func (p *blockParser) quoteMarker() bool {
	if p.indented() || !strings.HasPrefix(p.rest(), ">") {
		return false
	}
	p.skipSpace()
	p.advance(1, false)
	if p.spaceAt(p.offset) {
		p.advance(1, true)
	}
	return true
}

// begin opens the block that starts at the current position in b, if any.
// leaf is true if the block takes the rest of the line as its content.
func (p *blockParser) begin(b *block, lazy bool) (started, leaf bool) {
	if p.blank {
		return false, false
	}
	if p.indented() {
		if p.tip.node.Kind == Paragraph {
			return false, false
		}
		p.advance(4, true)
		p.open(CodeBlock)
		return true, true
	}

	rest := p.rest()
	switch rest[0] {
	case '>':
		p.closeUnmatched()
		p.quoteMarker()
		p.open(Quote)
		return true, false

	case '#':
		level := run(rest, '#')
		if level > 6 || level < len(rest) && !isSpace(rest[level]) {
			return false, false
		}
		h := p.open(Heading)
		h.node.Level = level
		text := strings.Trim(rest[level:], " \t")
		if trimmed := strings.TrimRight(text, "#"); trimmed == "" || isSpace(trimmed[len(trimmed)-1]) {
			text = strings.TrimRight(trimmed, " \t")
		}
		h.content.WriteString(text)
		p.offset = len(p.text)
		return true, true

	case '`', '~':
		n := run(rest, rest[0])
		if n < 3 || rest[0] == '`' && strings.Contains(rest[n:], "`") {
			return false, false
		}
		code := p.open(CodeBlock)
		code.fence = fence{char: rest[0], length: n, offset: p.indent}
		p.skipSpace()
		p.advance(n, false)
		return true, true

	case '$', '\\':
		end, body, ok := mathStart(rest)
		if !ok {
			return false, false
		}
		math := p.open(MathBlock)
		math.math, math.done = end, body != ""
		math.content.WriteString(body)
		p.offset = len(p.text)
		return true, true

	case '[':
		n := footnoteLabel(rest)
		if n == 0 || n == len(rest) || rest[n] != ':' {
			return false, false
		}
		p.closeUnmatched()
		p.skipSpace()
		p.advance(n+1, false)
		label := rest[2 : n-1]
		p.open(Footnote).node.Text = label
		p.footnotes[label] = true
		return true, false

	case '<':
		// The last kind, a lone tag, cannot interrupt a paragraph.
		if kind := htmlBlockStart(rest); kind > 0 && (kind < 7 || b.node.Kind != Paragraph && !lazy) {
			p.open(HTMLBlock).html = kind
			return true, true
		}
		return false, false
	}

	if b.node.Kind == Paragraph && (rest[0] == '=' || rest[0] == '-') &&
		strings.TrimRight(strings.TrimLeft(rest, rest[:1]), " \t") == "" {
		p.closeUnmatched()
		if !p.takeReferences(b) {
			b.node.Kind = Heading
			b.node.Level = 1
			if rest[0] == '-' {
				b.node.Level = 2
			}
			p.offset = len(p.text)
			return true, true
		}
	}
	if isRule(rest) {
		p.open(Rule)
		p.offset = len(p.text)
		return true, true
	}
	return p.startItem(b), false
}

func (p *blockParser) startItem(b *block) bool {
	rest := p.rest()
	m := marker{char: rest[0], offset: p.indent}
	width := 1
	ordered := false
	if !strings.ContainsRune("*+-", rune(rest[0])) {
		for width = 0; width < len(rest) && isDigit(rest[width]); width++ {
			m.start = m.start*10 + int(rest[width]-'0')
			if width == 9 {
				return false
			}
		}
		if width == 0 || width == len(rest) || rest[width] != '.' && rest[width] != ')' ||
			b.node.Kind == Paragraph && m.start != 1 {
			return false
		}
		m.char = rest[width]
		ordered = true
		width++
	}
	if width < len(rest) && !isSpace(rest[width]) ||
		b.node.Kind == Paragraph && strings.Trim(rest[width:], " \t") == "" {
		return false
	}

	p.closeUnmatched()
	p.skipSpace()
	p.advance(width, true)
	offset, column := p.offset, p.column
	for {
		p.advance(1, true)
		if p.column-column >= 5 || !p.spaceAt(p.offset) {
			break
		}
	}
	spaces := p.column - column
	if spaces >= 5 || spaces < 1 || p.offset == len(p.text) {
		// An empty item, or one that begins with indented code.
		spaces = 1
		p.offset, p.column, p.partial = offset, column, false
		if p.spaceAt(p.offset) {
			p.advance(1, true)
		}
	}
	m.padding = width + spaces

	if p.tip.node.Kind != List || p.tip.marker.char != m.char {
		list := p.open(List)
		list.marker = m
		list.node.Ordered, list.node.Start = ordered, m.start
	}
	p.open(Item).marker = m
	return true
}

func isRule(s string) bool {
	if s[0] != '*' && s[0] != '-' && s[0] != '_' {
		return false
	}
	count := 0
	for i := range len(s) {
		if s[i] == s[0] {
			count++
		} else if !isSpace(s[i]) {
			return false
		}
	}
	return count >= 3
}

// build turns a block into nodes. It comes last because inline content can
// refer to link definitions further down. Only a paragraph that ends in a
// table gives two nodes.
func (p *blockParser) build(b *block) []*Node {
	node := b.node
	switch node.Kind {
	case Heading:
		node.Children = p.inlines(b.content.String())
	case Quote:
		p.takeAlert(b)
	case Paragraph:
		text, table := p.table(b.content.String())
		node.Children = p.inlines(text)
		if text == "" {
			return []*Node{table}
		} else if table != nil {
			return []*Node{node, table}
		}
		if len(node.Children) == 1 && node.Children[0].Kind == Math && strings.HasPrefix(text, "$$") {
			return []*Node{{Kind: MathBlock, Text: node.Children[0].Text}}
		}
	}
	for _, child := range b.children {
		node.Children = append(node.Children, p.build(child)...)
	}
	if node.Kind == Item && len(b.children) > 0 && b.children[0].node.Kind == Paragraph {
		takeTask(node)
	}
	return []*Node{node}
}

// takeAlert turns a quote that begins with a line such as "[!NOTE]" or
// "[!NOTE] Title" into an alert.
func (p *blockParser) takeAlert(quote *block) {
	if len(quote.children) == 0 || quote.children[0].node.Kind != Paragraph {
		return
	}
	first := quote.children[0]
	line, rest, _ := strings.Cut(first.content.String(), "\n")
	name, ok := strings.CutPrefix(strings.TrimSpace(line), "[!")
	name, title, closed := strings.Cut(name, "]")
	name = strings.ToLower(name)
	if title != "" && !isSpace(title[0]) {
		return
	}
	if !ok || !closed || !slices.Contains([]string{"note", "tip", "important", "warning", "caution"}, name) {
		return
	}
	quote.node.Alert = name
	quote.node.Title = (&Node{Children: p.inlines(title)}).PlainText()
	first.content.Reset()
	first.content.WriteString(rest)
	if strings.TrimSpace(rest) == "" {
		quote.children = quote.children[1:]
	}
}

// footnoteLabel measures "[^label]", or returns 0 for none.
func footnoteLabel(s string) int {
	if !strings.HasPrefix(s, "[^") {
		return 0
	}
	end := strings.IndexAny(s[:min(len(s), 101)], "] \t\n")
	if end < 3 || s[end] != ']' {
		return 0
	}
	return end + 1
}

// takeTask turns a leading "[ ] " or "[x] " into the item's checkbox.
func takeTask(item *Node) {
	if len(item.Children) == 0 || item.Children[0].Kind != Paragraph || len(item.Children[0].Children) == 0 {
		return
	}
	text := item.Children[0].Children[0]
	if text.Kind != Text || len(text.Text) < 4 || text.Text[0] != '[' || text.Text[2] != ']' || !isSpace(text.Text[3]) {
		return
	}
	switch text.Text[1] {
	case 'x', 'X':
		item.Checked = true
	case ' ':
	default:
		return
	}
	item.Task = true
	text.Text = strings.TrimLeft(text.Text[4:], " \t")
}

func trimBlankLines(s string) string {
	for {
		i := strings.LastIndexByte(s, '\n')
		if strings.Trim(s[i+1:], " \t") != "" || i < 0 {
			return s
		}
		s = s[:i]
	}
}

func run(s string, char byte) int {
	n := 0
	for n < len(s) && s[n] == char {
		n++
	}
	return n
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' }
func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isAlpha(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }
