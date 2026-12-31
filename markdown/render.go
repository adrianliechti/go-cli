package markdown

import (
	"fmt"
	"maps"
	"math"
	"strings"

	"github.com/adrianliechti/go-cli/ansi"
	"github.com/adrianliechti/go-cli/highlight"
	"github.com/adrianliechti/go-cli/termtext"
)

// Theme holds the SGR sequence for each role, such as ansi.Fg(color). An
// empty sequence keeps the terminal's own style.
type Theme struct {
	Muted  string // markers, line numbers and destinations
	Border string // rules and the lines of tables and quotes
	Accent string // links and inline code
	Done   string // checked tasks
	Code   highlight.Theme
}

// DefaultTheme uses the terminal's own palette, so it suits light and dark
// backgrounds.
var DefaultTheme = Theme{
	Muted:  "\x1b[90m",
	Border: "\x1b[90m",
	Accent: "\x1b[36m",
	Done:   "\x1b[32m",
	Code:   highlight.DefaultTheme,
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
	width  int
	inLink bool
}

// Render is like the function Render. Options other than the width must not
// change between calls.
func (r *Renderer) Render(source string) []string {
	p := parseBlocks(source)
	if r.Width != r.width || !maps.Equal(p.refs, r.refs) {
		// A link definition can change any text before it.
		r.blocks = nil
	}
	previous := r.blocks
	r.blocks = make(map[string][]string, len(p.doc.children))
	r.refs, r.width = p.refs, r.Width

	width := r.Width
	if width <= 0 {
		width = math.MaxInt32
	}
	var lines []string
	for i, b := range p.doc.children {
		block, ok := previous[b.source]
		if !ok {
			block = r.join(p.build(b), width, false)
		}
		r.blocks[b.source] = block
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, block...)
	}
	return lines
}

// join renders blocks with a blank line in between, or without in a tight
// list.
func (r *Renderer) join(nodes []*Node, width int, tight bool) []string {
	var lines []string
	for i, node := range nodes {
		if i > 0 && !tight {
			lines = append(lines, "")
		}
		lines = append(lines, r.block(node, max(width, 1))...)
	}
	return lines
}

func (r *Renderer) block(node *Node, width int) []string {
	theme := r.Theme
	switch node.Kind {
	case Heading:
		marker := styled(theme.Muted, strings.Repeat("#", node.Level))
		return r.wrap(marker+" "+r.text(node, ansi.Bold), width)
	case Quote:
		bar := styled(theme.Border, "│ ") + r.textStart()
		return prefix(r.join(node.Children, width-2, false), bar, bar)
	case List:
		return r.list(node, width)
	case CodeBlock:
		return r.code(node, width)
	case HTMLBlock:
		return r.wrap(termtext.Sanitize(node.Text), width)
	case Rule:
		return []string{styled(theme.Border, strings.Repeat("─", min(width, 40)))}
	case Table:
		return r.table(node, width)
	}
	return r.wrap(r.text(node, ""), width)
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
	language, _, _ := strings.Cut(termtext.Sanitize(node.Info), " ")
	if language != "" {
		lines = r.wrap(styled(r.Theme.Muted, language), width)
	}
	source := termtext.Sanitize(strings.TrimSuffix(node.Text, "\n"))
	code := strings.Split(highlight.Render(source, language, r.Theme.Code), "\n")
	digits := max(3, len(fmt.Sprint(len(code))))
	rest := styled(r.Theme.Muted, strings.Repeat(" ", digits)+"│ ")
	for i, line := range code {
		number := styled(r.Theme.Muted, fmt.Sprintf("%*d│ ", digits, i+1)) + r.textStart()
		lines = append(lines, prefix(r.wrap(line, max(width-digits-2, 1)), number, rest)...)
	}
	return lines
}

// text renders the inline content of a node in one string.
func (r *Renderer) text(node *Node, style string) string {
	var out strings.Builder
	r.inline(&out, node.Children, style)
	return out.String()
}

func (r *Renderer) inline(out *strings.Builder, nodes []*Node, style string) {
	for _, node := range nodes {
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
			r.inline(out, node.Children, style+ansi.Italic)
		case Strong:
			r.inline(out, node.Children, style+ansi.Bold)
		case Strike:
			r.inline(out, node.Children, style+ansi.Strike)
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
	label := r.Theme.Accent + style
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
