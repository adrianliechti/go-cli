package markdown

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

// The examples come from the CommonMark specification. Rendering the tree as
// HTML checks its structure without a second expected format.
func TestCommonMark(t *testing.T) {
	data, err := os.ReadFile("testdata/commonmark.json")
	if err != nil {
		t.Fatal(err)
	}
	var examples []struct {
		Example  int
		Section  string
		Markdown string
		HTML     string
	}
	if err := json.Unmarshal(data, &examples); err != nil {
		t.Fatal(err)
	}
	for _, example := range examples {
		switch example.Example {
		case 602, 608, 611:
			continue // GitHub links URLs without angle brackets
		}
		got := toHTML(Parse(example.Markdown), false)
		if normalizeHTML(got) != normalizeHTML(example.HTML) {
			t.Errorf("example %d (%s)\n%q\n got %q\nwant %q", example.Example, example.Section, example.Markdown, got, example.HTML)
		}
	}
}

// Percent-encoding and the spelling of quotes are up to an HTML renderer.
func normalizeHTML(s string) string {
	return strings.NewReplacer("&quot;", `"`, "\n", "").Replace(s)
}

var escapeHTML = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

func escapeURL(s string) string {
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		escaped := c == '%' && i+2 < len(s) && strings.Trim(s[i+1:i+3], "0123456789abcdefABCDEF") == ""
		if c > ' ' && c < 0x7f && strings.IndexByte("\"<>\\^`{|}[]%", c) < 0 || escaped {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return escapeHTML.Replace(b.String())
}

func toHTML(n *Node, tight bool) string {
	var inner strings.Builder
	for _, child := range n.Children {
		inner.WriteString(toHTML(child, n.Kind == List && n.Tight || n.Kind == Item && tight))
	}
	body := inner.String()
	title := ""
	if n.Title != "" {
		title = ` title="` + escapeHTML.Replace(n.Title) + `"`
	}
	wrap := func(tag string) string { return "<" + tag + ">" + body + "</" + tag + ">" }
	switch n.Kind {
	case Paragraph:
		if tight {
			return body
		}
		return wrap("p")
	case Heading:
		return wrap(fmt.Sprintf("h%d", n.Level))
	case Quote:
		return wrap("blockquote")
	case List:
		if n.Ordered && n.Start != 1 {
			return fmt.Sprintf(`<ol start="%d">%s</ol>`, n.Start, body)
		}
		if n.Ordered {
			return wrap("ol")
		}
		return wrap("ul")
	case Item:
		return wrap("li")
	case CodeBlock:
		class := ""
		if fields := strings.Fields(n.Info); len(fields) > 0 {
			class = ` class="language-` + escapeHTML.Replace(fields[0]) + `"`
		}
		return "<pre><code" + class + ">" + escapeHTML.Replace(n.Text) + "</code></pre>"
	case Rule:
		return "<hr />"
	case Text:
		return escapeHTML.Replace(n.Text)
	case SoftBreak:
		return "\n"
	case HardBreak:
		return "<br />\n"
	case Code:
		return "<code>" + escapeHTML.Replace(n.Text) + "</code>"
	case Emphasis:
		return wrap("em")
	case Strong:
		return wrap("strong")
	case Strike:
		return wrap("del")
	case Link:
		return `<a href="` + escapeURL(n.Destination) + `"` + title + ">" + body + "</a>"
	case Image:
		return `<img src="` + escapeURL(n.Destination) + `" alt="` + escapeHTML.Replace(n.PlainText()) + `"` + title + " />"
	case HTML, HTMLBlock:
		return n.Text
	}
	return body
}
