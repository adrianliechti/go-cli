// Package markdown parses CommonMark with GitHub's tables, task lists,
// strikethrough, bare URLs, alerts, footnotes and math, and renders it as
// styled terminal text.
package markdown

import (
	"iter"
	"strings"
)

// Kind identifies a block or inline element.
type Kind uint8

const (
	Document Kind = iota
	Paragraph
	Heading
	Quote
	List
	Item
	CodeBlock
	HTMLBlock
	Rule
	Table
	Row
	Cell

	Text
	SoftBreak
	HardBreak
	Code
	Emphasis
	Strong
	Strike
	Link
	Image
	HTML

	MathBlock
	Math
	Footnote    // the block with the text
	FootnoteRef // the inline reference to it
)

// Align is the alignment of a table column.
type Align uint8

const (
	AlignNone Align = iota
	AlignLeft
	AlignCenter
	AlignRight
)

// Node is one element of a parsed document.
type Node struct {
	Kind     Kind
	Children []*Node

	// Text holds the literal content of Text, Code, CodeBlock, HTML and
	// HTMLBlock nodes, with escapes and entities already resolved in Text.
	// For Math and MathBlock it is the LaTeX source, and for Footnote and
	// FootnoteRef the label.
	Text string

	// Level is the level of a Heading, from 1 to 6.
	Level int

	// Alert is the type of a Quote that is an alert: "note", "tip",
	// "important", "warning" or "caution". Title is its own title, if any.
	Alert string

	// Info is the text after the opening fence of a CodeBlock.
	Info string

	// Destination and Title belong to Link and Image, and Title to an alert.
	Destination string
	Title       string

	// Auto is set for a Link that is only a URL or an email address.
	Auto bool

	// Ordered, Start and Tight belong to List. In a tight list no blank
	// line separates the items or their content.
	Ordered bool
	Start   int
	Tight   bool

	// Task and Checked belong to Item.
	Task    bool
	Checked bool

	// Align has one entry for each column of a Table. The first Row is
	// the header, and every Row has the same number of cells.
	Align []Align
}

// All yields the node and all its descendants in document order.
func (n *Node) All() iter.Seq[*Node] {
	return func(yield func(*Node) bool) { n.walk(yield) }
}

func (n *Node) walk(yield func(*Node) bool) bool {
	if !yield(n) {
		return false
	}
	for _, child := range n.Children {
		if !child.walk(yield) {
			return false
		}
	}
	return true
}

// PlainText returns the text of the node without any markup.
func (n *Node) PlainText() string {
	var out strings.Builder
	n.plainText(&out)
	return out.String()
}

func (n *Node) plainText(out *strings.Builder) {
	switch {
	case n.Kind == SoftBreak || n.Kind == HardBreak:
		out.WriteByte('\n')
	case n.Kind == FootnoteRef:
		out.WriteString("[^" + n.Text + "]")
	case len(n.Children) == 0:
		out.WriteString(n.Text)
	default:
		for _, child := range n.Children {
			child.plainText(out)
		}
	}
}
