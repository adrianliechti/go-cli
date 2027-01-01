package markdown

import (
	"html"
	"slices"
	"strings"
)

// The HTML that stands for something in a terminal. A Document only
// groups its content.
var inlineTags = map[string]Kind{
	"b": Strong, "strong": Strong, "i": Emphasis, "em": Emphasis, "cite": Emphasis, "var": Emphasis, "dfn": Emphasis,
	"s": Strike, "del": Strike, "strike": Strike, "code": Code, "kbd": Code, "samp": Code, "tt": Code, "a": Link,
	"u": Document, "ins": Document, "mark": Document, "small": Document, "big": Document, "span": Document, "font": Document,
	"abbr": Document, "q": Document, "sub": Document, "sup": Document,
}

// Tags of an HTML block that can go without losing anything but the layout.
const layoutTags = " details summary p div center section article header footer main figure figcaption picture ul ol li h1 h2 h3 h4 h5 h6 "

// tagName returns the lower case name of an HTML tag, or "" for a comment or
// another construct.
func tagName(tag string) (name string, closing bool) {
	name, closing = strings.CutPrefix(strings.TrimPrefix(tag, "<"), "/")
	end := 0
	for end < len(name) && (isAlpha(name[end]) || isDigit(name[end]) || name[end] == '-') {
		end++
	}
	return strings.ToLower(name[:end]), closing
}

// attribute returns the value of an attribute in an HTML tag.
func attribute(tag, name string) string {
	lower := []byte(tag)
	for i, c := range lower {
		if c >= 'A' && c <= 'Z' {
			lower[i] = c | 0x20
		}
	}
	for from := 0; ; {
		i := strings.Index(string(lower[from:]), name)
		if i < 0 {
			return ""
		}
		i += from
		from = i + len(name)
		rest := strings.TrimLeft(tag[min(from, len(tag)):], " \t\n")
		if i == 0 || !isSpace(tag[i-1]) && tag[i-1] != '\n' || !strings.HasPrefix(rest, "=") {
			continue
		}
		rest = strings.TrimLeft(rest[1:], " \t\n")
		if rest == "" {
			return ""
		}
		if rest[0] == '"' || rest[0] == '\'' {
			value, _, _ := strings.Cut(rest[1:], rest[:1])
			return html.UnescapeString(value)
		}
		if end := strings.IndexAny(rest, " \t\n>"); end >= 0 {
			rest = rest[:end]
		}
		return html.UnescapeString(rest)
	}
}

// format replaces pairs of HTML tags among siblings by the elements they stand
// for. Tags without a partner and unknown tags, such as <T>, stay as text.
func format(nodes []*Node) []*Node {
	found := false
	for _, node := range nodes {
		found = found || node.Kind == HTML
	}
	if !found {
		return nodes
	}

	// Tags stay in the result until their partner follows, so that those without
	// one do not need to be put back.
	type tag struct {
		name  string
		index int // in result
	}
	var result []*Node
	var stack []tag
	open := map[string]int{}
	for _, node := range nodes {
		if node.Kind != HTML {
			result = append(result, node)
			continue
		}
		name, closing := tagName(node.Text)
		kind, paired := inlineTags[name]
		switch {
		case name == "" && strings.HasPrefix(node.Text, "<!--"):
		case name == "br":
			result = append(result, &Node{Kind: HardBreak})
		case name == "img" && attribute(node.Text, "src") != "":
			image := &Node{Kind: Image, Destination: attribute(node.Text, "src")}
			if alt := attribute(node.Text, "alt"); alt != "" {
				image.Children = []*Node{{Kind: Text, Text: alt}}
			}
			result = append(result, image)
		case paired && !closing:
			stack = append(stack, tag{name, len(result)})
			open[name]++
			result = append(result, node)
		case paired && open[name] > 0:
			// Tags that are still open within the element have no partner.
			top := tag{}
			for top.name != name {
				top = stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				open[top.name]--
			}
			body := slices.Clone(result[top.index+1:])
			result = append(result[:top.index], htmlElement(kind, name, result[top.index].Text, body))
		default:
			result = append(result, node)
		}
	}
	return result
}

func htmlElement(kind Kind, name, tag string, body []*Node) *Node {
	node := &Node{Kind: kind, Children: body}
	switch {
	case kind == Code:
		return &Node{Kind: Code, Text: node.PlainText()}
	case kind == Link:
		node.Destination = attribute(tag, "href")
		if node.Destination == "" {
			node.Kind = Document
		}
	case name == "sup":
		return &Node{Kind: Text, Text: script(node.PlainText(), superscripts, "^")}
	case name == "sub":
		return &Node{Kind: Text, Text: script(node.PlainText(), subscripts, "_")}
	}
	return node
}

// htmlContent returns the content of an HTML block, one entry for each line.
// It reports false for a block with tags that have no counterpart here, which
// is better shown as it is.
func htmlContent(source string) ([][]*Node, bool) {
	p := &inlineParser{text: source}
	var lines [][]*Node
	var line, summary []*Node
	inSummary := false
	add := func(node *Node) {
		if inSummary {
			summary = append(summary, node)
		} else {
			line = append(line, node)
		}
	}
	flush := func() {
		line = format(line)
		if text := (&Node{Children: line}).PlainText(); strings.TrimSpace(text) != "" || hasImage(line) {
			lines = append(lines, line)
		}
		line = nil
	}
	// A heading or summary ends at its closing tag, and so does its style.
	strong := func(marker string) {
		inSummary = false
		if text := (&Node{Children: summary}).PlainText(); strings.TrimSpace(text) != "" {
			line = []*Node{{Kind: Text, Text: marker}, {Kind: Strong, Children: format(summary)}}
		}
		summary = nil
		flush()
	}
	marker := ""
	for p.pos < len(source) {
		rest := source[p.pos:]
		n := 0
		if rest[0] == '<' {
			n = p.htmlTag(rest)
		}
		if n == 0 {
			if n = 1 + strings.IndexAny(rest[1:], "<\n"); n == 0 {
				n = len(rest)
			}
			if rest[0] == '\n' {
				n = 1
				if inSummary {
					add(&Node{Kind: Text, Text: " "})
				} else {
					flush()
				}
			} else {
				text := rest[:n]
				if !inSummary && len(line) == 0 {
					text = strings.TrimLeft(text, " \t")
				}
				add(&Node{Kind: Text, Text: html.UnescapeString(text)})
			}
			p.pos += n
			continue
		}
		tag := rest[:n]
		p.pos += n
		name, closing := tagName(tag)
		_, inline := inlineTags[name]
		switch {
		case strings.HasPrefix(tag, "<!--"):
		case inline || name == "br" || name == "img":
			add(&Node{Kind: HTML, Text: tag})
		case name == "summary" || len(name) == 2 && name[0] == 'h' && isDigit(name[1]):
			if inSummary {
				strong(marker)
			}
			flush()
			if !closing {
				inSummary, marker = true, ""
				if name == "summary" {
					marker = "▾ "
				}
			}
		case name != "" && strings.Contains(layoutTags, " "+name+" "):
			if inSummary {
				strong(marker)
			}
			flush()
			if name == "li" && !closing {
				line = []*Node{{Kind: Text, Text: "• "}}
			}
		default:
			return nil, false
		}
	}
	if inSummary {
		strong(marker)
	}
	flush()
	return lines, true
}

func hasImage(nodes []*Node) bool {
	for _, node := range nodes {
		for node := range node.All() {
			if node.Kind == Image {
				return true
			}
		}
	}
	return false
}
