package markdown

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/adrianliechti/go-cli/ansi"
	"github.com/adrianliechti/go-cli/highlight"
	"github.com/adrianliechti/go-cli/termtext"
)

// Theme holds the SGR sequence for each role, such as ansi.Fg(color). An
// empty sequence keeps the terminal's own style.
type Theme struct {
	Muted   string // markers, line numbers and destinations
	Border  string // rules and the lines of tables and quotes
	Accent  string // links and inline code
	Heading string // headings of the first two levels
	Done    string // checked tasks
	Code    highlight.Theme

	// Alerts has the style for each type of alert, such as "note".
	Alerts map[string]string
}

// DefaultTheme uses the terminal's own palette, so it suits light and dark
// backgrounds.
var DefaultTheme = Theme{
	Muted:  "\x1b[90m",
	Border: "\x1b[90m",
	Accent: "\x1b[36m",
	Done:   "\x1b[32m",
	Code:   highlight.DefaultTheme,
	Alerts: map[string]string{
		"note":      "\x1b[34m",
		"tip":       "\x1b[32m",
		"important": "\x1b[35m",
		"warning":   "\x1b[33m",
		"caution":   "\x1b[31m",
	},
}

// Options configures the output. The zero value gives long lines with links
// and emphasis, but without colors.
type Options struct {
	Width int // zero for unlimited
	Theme Theme

	// LineBreaks keeps the line breaks inside a paragraph, as chats do,
	// instead of filling the lines.
	LineBreaks bool

	// Selectable adds invisible marks, with which termtext.Unwrap returns the
	// text of selected lines without wrapping, line numbers and quote bars.
	Selectable bool

	// Link returns the hyperlink for a destination, or "" to show the
	// destination instead. By default, a destination links to itself.
	Link func(destination string) string

	// CodeLink returns the hyperlink for inline code that names something
	// to open, such as a file.
	CodeLink func(code string) string
}

// Render returns the lines of a document for a terminal. Each line fits the
// width and carries its own styles. Escape sequences and invisible characters
// in the source are removed.
func Render(source string, options Options) []string {
	r := Renderer{Options: options}
	return r.Render(source)
}

// Renderer renders a document that changes, such as a reply that is still
// arriving. It keeps the lines of the blocks that stay the same.
type Renderer struct {
	Options

	blocks map[string][]string // lines by source
	refs   map[string]reference
	notes  map[string]bool
	width  int
	inLink bool
}

// Render is like the function Render. Options other than the width must not
// change between calls.
func (r *Renderer) Render(source string) []string {
	p := parsePartial(source)
	if r.Width != r.width || !maps.Equal(p.refs, r.refs) || !maps.Equal(p.footnotes, r.notes) {
		// A link definition or footnote can change any text before it.
		r.blocks = nil
	}
	previous := r.blocks
	r.blocks = make(map[string][]string, len(p.doc.children))
	r.refs, r.notes, r.width = p.refs, p.footnotes, r.Width

	width := r.Width
	if width <= 0 {
		width = math.MaxInt32
	}
	var lines []string
	last := Document
	for _, b := range p.doc.children {
		block, ok := previous[b.source]
		if !ok {
			block = r.join(p.build(b), width, false)
		}
		r.blocks[b.source] = block
		if len(block) == 0 {
			continue // such as a comment
		}
		if separate(last, b.node.Kind) {
			lines = append(lines, "")
		}
		last = b.node.Kind
		lines = append(lines, block...)
	}
	return lines
}

// parsePartial parses a document that may still be arriving. A marker alone on
// the last line has no content yet, and could turn into something else: the
// first "-" of a list would show the paragraph before it as a heading.
func parsePartial(source string) *blockParser {
	p := parseBlocks(source)
	start := strings.LastIndexAny(source, "\r\n") + 1
	line := strings.TrimSpace(strings.TrimLeft(source[start:], "> \t"))
	if strings.TrimSpace(source[:start]) == "" || strings.TrimSpace(source[start:]) == "" ||
		!slices.Contains([]string{"", "-", "--", "*", "**", "+", "=", "`", "``", "#", "##", "###", "####", "#####", "######"}, line) {
		return p
	}
	for b := p.doc.lastChild(); b != nil; b = b.lastChild() {
		if kind := b.node.Kind; kind == CodeBlock || kind == MathBlock || kind == HTMLBlock {
			return p
		}
	}
	return parseBlocks(source[:start])
}

// separate reports whether a blank line belongs between two blocks. The first
// block follows the Document, and footnotes form a list.
func separate(previous, next Kind) bool {
	return previous != Document && !(previous == Footnote && next == Footnote)
}

// join renders blocks with a blank line in between, or without in a tight
// list.
func (r *Renderer) join(nodes []*Node, width int, tight bool) []string {
	var lines []string
	last := Document
	for _, node := range nodes {
		block := r.block(node, max(width, 1))
		if len(block) == 0 {
			continue
		}
		if !tight && separate(last, node.Kind) {
			lines = append(lines, "")
		}
		last = node.Kind
		lines = append(lines, block...)
	}
	return lines
}

func (r *Renderer) block(node *Node, width int) []string {
	theme := r.Theme
	switch node.Kind {
	case Heading:
		return r.wrap(r.text(node, r.heading(node.Level)), width)
	case Quote:
		if node.Alert != "" {
			style := theme.Alerts[node.Alert]
			title := termtext.Sanitize(node.Title)
			if title == "" {
				title = strings.ToUpper(node.Alert[:1]) + node.Alert[1:]
			}
			lines := r.wrap(styled(style+ansi.Bold, title), max(width-2, 1))
			lines = append(lines, r.join(node.Children, width-2, false)...)
			bar := styled(style, "│ ") + r.textStart()
			return prefix(lines, bar, bar)
		}
		bar := styled(theme.Border, "│ ") + r.textStart()
		return prefix(r.join(node.Children, width-2, false), bar, bar)
	case List:
		return r.list(node, width)
	case CodeBlock:
		return r.code(node, width)
	case HTMLBlock:
		return r.html(node, width)
	case MathBlock:
		var lines []string
		for line := range strings.SplitSeq(termtext.Sanitize(latexText(node.Text)), "\n") {
			lines = append(lines, r.wrap(styled(ansi.Italic, line), max(width-2, 1))...)
		}
		return prefix(lines, "  ", "  ")
	case Footnote:
		marker := r.footnote(node.Text)
		indent := termtext.Width(marker) + 1
		content := r.join(node.Children, width-indent, false)
		if len(content) == 0 {
			content = []string{""}
		}
		return prefix(content, marker+" ", strings.Repeat(" ", indent))
	case Rule:
		return []string{styled(theme.Border, strings.Repeat("─", min(width, 40)))}
	case Table:
		return r.table(node, width)
	}
	return r.wrap(r.text(node, ""), width)
}

// heading tells the levels apart without a marker.
func (r *Renderer) heading(level int) string {
	switch level {
	case 1:
		return r.Theme.Heading + ansi.Bold + ansi.Underline
	case 2:
		return r.Theme.Heading + ansi.Bold
	case 3:
		return ansi.Bold
	}
	return ansi.Bold + ansi.Italic
}

// footnote returns the marker of a footnote, a raised number if possible.
func (r *Renderer) footnote(label string) string {
	label = termtext.Truncate(termtext.Sanitize(label), 16, "…")
	if strings.Trim(label, "0123456789") == "" {
		return styled(r.Theme.Accent, script(label, superscripts, ""))
	}
	return styled(r.Theme.Accent, "["+label+"]")
}

func (r *Renderer) html(node *Node, width int) []string {
	content, ok := htmlContent(node.Text)
	if !ok {
		return r.wrap(termtext.Sanitize(node.Text), width)
	}
	var lines []string
	for _, line := range content {
		lines = append(lines, r.wrap(r.text(&Node{Children: line}, ""), width)...)
	}
	return lines
}

func (r *Renderer) wrap(text string, width int) []string {
	if r.Selectable {
		return termtext.WrapMarked(text, width)
	}
	return termtext.Wrap(text, width)
}

func (r *Renderer) textStart() string {
	if r.Selectable {
		return termtext.TextStart
	}
	return ""
}

func (r *Renderer) list(list *Node, width int) []string {
	indent := 2
	if list.Ordered {
		indent = len(fmt.Sprint(list.Start+len(list.Children)-1)) + 2
	}
	var lines []string
	for i, item := range list.Children {
		if i > 0 && !list.Tight {
			lines = append(lines, "")
		}
		marker := styled(r.Theme.Muted, "•")
		switch {
		case item.Checked:
			marker = styled(r.Theme.Done, "✔")
		case item.Task:
			marker = styled(r.Theme.Muted, "□")
		case list.Ordered:
			marker = styled(r.Theme.Muted, fmt.Sprintf("%d.", list.Start+i))
		}
		content := r.join(item.Children, width-indent, list.Tight)
		if len(content) == 0 {
			content = []string{""}
		}
		lines = append(lines, prefix(content, termtext.Pad(marker, indent), strings.Repeat(" ", indent))...)
	}
	return lines
}

func (r *Renderer) code(node *Node, width int) []string {
	var lines []string
	language, meta, _ := strings.Cut(termtext.Sanitize(node.Info), " ")
	label := styled(r.Theme.Muted, language)
	if name := codeTitle(meta); name != "" {
		text := styled(r.Theme.Accent, name)
		if r.CodeLink != nil {
			text = ansi.Hyperlink(text, r.CodeLink(name))
		}
		if label != "" {
			label += styled(r.Theme.Muted, " · ")
		}
		label += text
	}
	if label != "" {
		lines = r.wrap(label, width)
	}
	marked := markedLines(meta)
	source := termtext.Sanitize(strings.TrimSuffix(node.Text, "\n"))
	code := strings.Split(highlight.Render(source, language, r.Theme.Code), "\n")
	digits := max(3, len(fmt.Sprint(len(code))))
	for i, line := range code {
		style := r.Theme.Muted
		if marked(i + 1) {
			style = r.Theme.Accent + ansi.Bold
		}
		rest := styled(style, strings.Repeat(" ", digits)+"│ ")
		number := styled(style, fmt.Sprintf("%*d│ ", digits, i+1)) + r.textStart()
		lines = append(lines, prefix(r.wrap(line, max(width-digits-2, 1)), number, rest)...)
	}
	return lines
}

// codeTitle returns the name in the text after a language, as in
// "file=main.go" or `title="main.go"`.
func codeTitle(meta string) string {
	for _, name := range []string{"title", "file", "filename"} {
		if value := attribute(" "+meta, name); value != "" {
			return value
		}
	}
	return ""
}

// markedLines reads the lines to point out, as in "{2,4-6}".
func markedLines(meta string) func(line int) bool {
	var ranges [][2]int
	_, list, _ := strings.Cut(" "+meta, " {")
	list, _, closed := strings.Cut(list, "}")
	if closed {
		for part := range strings.SplitSeq(list, ",") {
			from, to, ranged := strings.Cut(strings.TrimSpace(part), "-")
			first, err := strconv.Atoi(from)
			last := first
			if ranged && err == nil {
				last, err = strconv.Atoi(to)
			}
			if err != nil {
				return func(int) bool { return false }
			}
			ranges = append(ranges, [2]int{first, last})
		}
	}
	return func(line int) bool {
		return slices.ContainsFunc(ranges, func(r [2]int) bool { return r[0] <= line && line <= r[1] })
	}
}

// text renders the inline content of a node in one string.
func (r *Renderer) text(node *Node, style string) string {
	var out strings.Builder
	r.inline(&out, node.Children, style)
	return out.String()
}

func (r *Renderer) inline(out *strings.Builder, nodes []*Node, style string) {
	for _, node := range format(nodes) {
		text := termtext.Sanitize(node.Text)
		switch node.Kind {
		case Text, HTML:
			out.WriteString(styled(style, text))
		case SoftBreak:
			if r.LineBreaks {
				out.WriteByte('\n')
			} else {
				out.WriteByte(' ')
			}
		case HardBreak:
			out.WriteByte('\n')
		case Emphasis:
			r.inline(out, node.Children, with(style, ansi.Italic))
		case Strong:
			r.inline(out, node.Children, with(style, ansi.Bold))
		case Strike:
			r.inline(out, node.Children, with(style, ansi.Strike))
		case Document:
			r.inline(out, node.Children, style)
		case Math:
			formula := strings.ReplaceAll(latexText(node.Text), "\n", " ")
			out.WriteString(styled(with(style, ansi.Italic), termtext.Sanitize(formula)))
		case FootnoteRef:
			out.WriteString(r.footnote(node.Text))
		case Code:
			text = styled(style+r.Theme.Accent, text)
			if r.CodeLink != nil && !r.inLink {
				text = ansi.Hyperlink(text, r.CodeLink(node.Text))
			}
			out.WriteString(text)
		case Link, Image:
			r.link(out, node, style)
		}
	}
}

func (r *Renderer) link(out *strings.Builder, node *Node, style string) {
	label := style
	if !strings.Contains(style, r.Theme.Accent) {
		label = r.Theme.Accent + style
	}
	var inner strings.Builder
	if node.Kind == Image {
		inner.WriteString(styled(label, "[image] "))
	}
	nested := r.inLink
	r.inLink = true
	r.inline(&inner, node.Children, label)
	r.inLink = nested
	text := inner.String()

	target := node.Destination
	if r.Link != nil {
		target = r.Link(target)
	}
	if nested || termtext.ValidHyperlink(target) {
		if !nested {
			text = ansi.Hyperlink(text, target)
		}
		out.WriteString(text)
		return
	}
	out.WriteString(text)
	destination := termtext.Sanitize(node.Destination)
	if destination != "" && destination != node.PlainText() {
		out.WriteString(styled(style+r.Theme.Muted, " ("+destination+")"))
	}
}

// with adds to a style unless it is part of it already. Otherwise, each word in
// deeply nested emphasis would get longer and longer sequences.
func with(style, add string) string {
	if strings.Contains(style, add) {
		return style
	}
	return style + add
}

// styled resets after the text, unless there is no style to reset.
func styled(style, text string) string {
	if style == "" || text == "" {
		return text
	}
	return style + text + ansi.Reset
}

func prefix(lines []string, first, rest string) []string {
	for i, line := range lines {
		if i == 0 {
			lines[i] = first + line
		} else if line != "" || strings.TrimSpace(rest) != "" {
			lines[i] = rest + line
		}
	}
	return lines
}
