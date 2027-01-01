package markdown

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/adrianliechti/go-cli/termtext"
)

func TestGitHubExtensions(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"~~a~~ ~b~ ~~~c~~~", "<p><del>a</del> <del>b</del> ~~~c~~~</p>"},
		{"~~a *b*~ c~~", "<p><del>a <em>b</em>~ c</del></p>"},
		{"see https://a.b/c_d_(e).", `<p>see <a href="https://a.b/c_d_(e)">https://a.b/c_d_(e)</a>.</p>`},
		{"(www.a.b/x)", `<p>(<a href="http://www.a.b/x">www.a.b/x</a>)</p>`},
		{"**https://a.b**", `<p><strong><a href="https://a.b">https://a.b</a></strong></p>`},
		{"[https://a.b](/c)", `<p><a href="/c">https://a.b</a></p>`},
		{"`https://a.b` xhttps://a.b https://", "<p><code>https://a.b</code> xhttps://a.b https://</p>"},
		{"参照https://a.b。次", `<p>参照https://a.b。次</p>`},
	} {
		if got := normalizeHTML(toHTML(Parse(tc.source), false)); got != tc.want {
			t.Errorf("%q\n got %s\nwant %s", tc.source, got, tc.want)
		}
	}
}

func TestTasks(t *testing.T) {
	items := Parse("- [x] a\n- [ ] b\n- [y] c\n- [x]d\n- `[x] e`").Children[0].Children
	for i, want := range []struct {
		task, checked bool
		text          string
	}{{true, true, "a"}, {true, false, "b"}, {false, false, "[y] c"}, {false, false, "[x]d"}, {false, false, "[x] e"}} {
		item := items[i]
		if item.Task != want.task || item.Checked != want.checked || item.PlainText() != want.text {
			t.Errorf("item %d = %+v %q", i, item, item.PlainText())
		}
	}
}

func TestTables(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"| a | b |\n|:-:|--:|\n| 1 |\n| `x\\|y` | 2 | 3 |", "a,b;1,;x|y,2"},
		{"text\na | b\n-|-\n1 | 2\n\nafter", "a,b;1,2"},
		{"a\n:-", "a"},
		{"a | b\n---\n1 | 2", ""},        // a heading
		{"a | b\n--- | --- | ---\n", ""}, // columns do not match
		{"a\n-", ""},
	} {
		var rows []string
		for node := range Parse(tc.source).All() {
			if node.Kind == Row {
				var cells []string
				for _, cell := range node.Children {
					cells = append(cells, cell.PlainText())
				}
				rows = append(rows, strings.Join(cells, ","))
			}
		}
		if got := strings.Join(rows, ";"); got != tc.want {
			t.Errorf("%q\n got %s\nwant %s", tc.source, got, tc.want)
		}
	}
	table := Parse("a|b|c|d\n-|:-|:-:|-:").Children[0]
	if want := []Align{AlignNone, AlignLeft, AlignCenter, AlignRight}; !slices.Equal(table.Align, want) {
		t.Errorf("alignment = %v, want %v", table.Align, want)
	}
}

const sample = `# A ` + "`b`" + `

Some *long* **text**
with a [link](https://a.b) and ~~more~~.

- one two three
- two
  1. nested

     para
- [x] done

> quote
>
> - item

` + "```go\nfunc main() { fmt.Println(\"hi\") }\n```" + `

| Name | Value |
|------|------:|
| a    |    12 |

---
<b>[ref]</b> ![alt](x.png)

[ref]: https://c.d
`

func plain(lines []string) string { return termtext.Strip(strings.Join(lines, "\n")) }

func TestRender(t *testing.T) {
	const want = `A b

Some long text
with a link and
more.

• one two three
• two
  1. nested

     para
✔ done

│ quote
│ 
│ • item

go
  1│ func main() {
   │ fmt.Println("
   │ hi") }

Name │ Value
─────┼──────
a    │    12

──────────────────

ref [image] alt
(x.png)`
	if got := plain(Render(sample, Options{Width: 18, Theme: DefaultTheme})); got != want {
		t.Errorf("got\n%s", got)
	}
	if got := strings.Join(Render("*a* `b` [c](/d) \x1b[31me\u202e", Options{}), "\n"); got != "\x1b[3ma\x1b[0m b c (/d) e" {
		t.Errorf("without a theme: %q", got)
	}
}

func TestNarrowTableListsRecords(t *testing.T) {
	const source = "| Name | Description |\n|---|---|\n| **alpha** | useful details about it |\n| 日本語 | [source](https://a.b) |"
	want := "Name: alpha\nDescription:\nuseful\ndetails\nabout it\n\nName: 日本語\nDescription:\nsource"
	if got := plain(Render(source, Options{Width: 12})); got != want {
		t.Errorf("got\n%s", got)
	}
}

func TestLinks(t *testing.T) {
	options := Options{
		Link: func(destination string) string {
			if destination == "main.go" {
				return "file:///src/main.go"
			}
			return ""
		},
		CodeLink: func(code string) string { return "file:///" + code },
	}
	const end = "\x1b]8;;\x1b\\"
	for source, want := range map[string]string{
		"[a](main.go)":   "\x1b]8;;file:///src/main.go\x1b\\a" + end,
		"[a](other)":     "a (other)",
		"[`a`](main.go)": "\x1b]8;;file:///src/main.go\x1b\\a" + end,
		"`x.go`":         "\x1b]8;;file:///x.go\x1b\\x.go" + end,
	} {
		if got := strings.Join(Render(source, options), "\n"); got != want {
			t.Errorf("%q: got %q, want %q", source, got, want)
		}
	}
}

// A reply grows piece by piece, and reused blocks must not show.
func TestRendererMatchesRender(t *testing.T) {
	var r Renderer
	for _, width := range []int{40, 12} {
		r.Options = Options{Width: width, Theme: DefaultTheme}
		for end := range len(sample) + 1 {
			source := sample[:end]
			if got, want := r.Render(source), Render(source, r.Options); !slices.Equal(got, want) {
				t.Fatalf("width %d after %q\n got %q\nwant %q", width, source, got, want)
			}
		}
	}
}

func TestLineBreaks(t *testing.T) {
	const source = "a\nb  \nc\n\n- d\n  e"
	if got, want := plain(Render(source, Options{Width: 9})), "a b\nc\n\n• d e"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := plain(Render(source, Options{Width: 9, LineBreaks: true})), "a\nb\nc\n\n• d\n  e"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

const extended = `# Title

> [!TIP]
> Use *this*.

<details>
<summary>Click <b>me</b></summary>

Hidden $e^{i\pi} + 1 = 0$.

</details>

$$
\sum_{k=1}^{n} k = \frac{n(n+1)}{2}
$$

One.[^1] Two.[^why]

[^1]: First with ` + "`code`" + `.
[^why]: Second

    more
`

func TestExtensions(t *testing.T) {
	const want = `Title

│ Tip
│ Use this.

▾ Click me

Hidden e^(iπ) + 1 = 0.

  ∑ₖ₌₁ⁿ k = n(n+1)/2

One.¹ Two.[why]

¹ First with code.
[why] Second

      more`
	if got := plain(Render(extended, Options{Width: 60, Theme: DefaultTheme})); got != want {
		t.Errorf("got\n%s", got)
	}
	var r Renderer
	r.Options = Options{Width: 30, Theme: DefaultTheme}
	for end := range len(extended) + 1 {
		if got, want := r.Render(extended[:end]), Render(extended[:end], r.Options); !slices.Equal(got, want) {
			t.Fatalf("after %q\n got %q\nwant %q", extended[:end], got, want)
		}
	}
}

func TestMarkedCodeLines(t *testing.T) {
	theme := Theme{Accent: "\x1b[36m"}
	lines := Render("```go {1,3-4}\na\nb\nc\nd\ne\n```", Options{Theme: theme})
	for i, want := range []bool{true, false, true, true, false} {
		if got := strings.Contains(lines[i+1], theme.Accent); got != want {
			t.Errorf("line %d marked: %t, want %t", i+1, got, want)
		}
	}
}

func TestMarkersThatStillArriveAreHidden(t *testing.T) {
	for source, want := range map[string]string{
		"text\n-":              "text",
		"text\n\n##":           "text",
		"- a\n- ":              "• a",
		"> a\n> -":             "│ a",
		"text\n`":              "text",
		"The answer is\n\n42.": "The answer is\n\n42.",
		"```\na\n-":            "  1│ a\n  2│ -",
		"-":                    "•",
		"text\n-\n":            "text",
	} {
		if got := strings.TrimRight(plain(Render(source, Options{})), " "); got != want {
			t.Errorf("%q: got %q, want %q", source, got, want)
		}
	}
	// A finished underline still makes a heading.
	if got := Render("text\n---", Options{})[0]; !strings.Contains(got, "\x1b[1m") {
		t.Errorf("heading = %q", got)
	}
}

// Text that only looks like an extension has to stay as it is.
func TestExtensionsLeaveOrdinaryText(t *testing.T) {
	for source, want := range map[string]string{
		"It costs $5 or $10, not 7$.":          "It costs $5 or $10, not 7$.",
		"$5-$10 and $HOME/$PATH":               "$5-$10 and $HOME/$PATH",
		"pid $$ and `$x$`":                     "pid $$ and $x$",
		"$$ is the pid\n\nnext":                "$$ is the pid\n\nnext",
		"a \\$x$ b":                            "a $x$ b",
		"Map<K, V> of <T> and <path>":          "Map<K, V> of <T> and <path>",
		"The <b> tag":                          "The <b> tag",
		"[^a-z] and [^1]":                      "[^a-z] and [^1]",
		"> [!NOTE]x":                           "│ [!NOTE]x",
		"> [!tip] Use **this**\n> x":           "│ Use this\n│ x",
		"5~10 and 20~30, ~a~":                  "5~10 and 20~30, a",
		"```go title=\"a b.go\"\nx\n```":       "go · a b.go\n  1│ x",
		"> [!OTHER]\n> x":                      "│ [!OTHER] x",
		"> [!NOTE] x":                          "│ x",
		"<script>\nalert(1)\n</script>":        "<script>\nalert(1)\n</script>",
		"<table><tr><td>a</td></tr></table>":   "<table><tr><td>a</td></tr></table>",
		"a\n\n<!-- hidden -->\n\nb":            "a\n\nb",
		"a <!-- hidden -->b":                   "a b",
		"<ul>\n  <li>a &amp; b</li>\n</ul>":    "• a & b",
		"H<sub>2</sub>O x<sup>2</sup><br>next": "H₂O x²\nnext",
		"<a href=\"https://a.b\">c</a>":        "c",
		"<b><i>a</b></i>c<b>":                  "<i>a</i>c<b>",
		"<b>a<i>b<code>c</i>d":                 "<b>ab<code>cd",
		"<b><i>a</b>":                          "<i>a",
		"<KBD>Ctrl</KBD> <img alt=c src='d'>":  "Ctrl [image] c (d)",
		"<h2 align=center>Name</h2>":           "Name",
		"[^1]: https://a.b\n\nsee[^1]":         "¹ https://a.b\n\nsee¹",
	} {
		if got := plain(Render(source, Options{})); got != want {
			t.Errorf("%q: got %q, want %q", source, got, want)
		}
	}
}

func TestMath(t *testing.T) {
	for source, want := range map[string]string{
		`x\in\mathbb{R}`:                                 "x ∈ ℝ",
		`\frac{a+b}{2a}`:                                 "(a+b)/(2a)",
		`\frac{dy}{dx}`:                                  "dy/dx",
		`\sqrt{x+1} + \sqrt[3]{2}`:                       "√(x+1) + ∛2",
		`a_{ij}^{-1}, x_Q, 90^\circ`:                     "aᵢⱼ⁻¹, x_Q, 90°",
		`\left( \text{if } x \leq 1 \right)`:             "( if x ≤ 1 )",
		`\begin{aligned} a &= b \\ c &= d \end{aligned}`: "a = b\nc = d",
		`O(n \log n)`:                                    "O(n log n)",
		`\unknown{x}`:                                    `\unknown{x}`,
		`\hat{x}\`:                                       "x\u0302\\",
		`{{\frac{`:                                       "/",
	} {
		if got := latexText(source); got != want {
			t.Errorf("%s: got %q, want %q", source, got, want)
		}
	}
}

func TestLongInputIsFast(t *testing.T) {
	const n = 20_000
	sources := map[string]string{
		"nested emphasis": strings.Repeat("**a ", n) + strings.Repeat(" b**", n),
		"nested tags":     strings.Repeat("<b><i>", n) + "a" + strings.Repeat("</b>", n),
		"long code":       "<code>" + strings.Repeat("a<T>", n) + "</code>",
		"long block":      "<div>\n" + strings.Repeat("<b>a\n", n),
	}
	for _, part := range []string{"$", "$$", "$a", `\(`, "<b>", "</b>", "[^1]", "[^a", "<b></i>", "<!--", "$$\n", "<summary>", `$\$`} {
		sources[part] = strings.Repeat(part, n)
	}
	for name, source := range sources {
		start := time.Now()
		Render(source, Options{Width: 80, Theme: DefaultTheme})
		if took := time.Since(start); took > 3*time.Second {
			t.Errorf("%q took %s", name, took)
		}
	}
	latexText(strings.Repeat("{", 100_000))
}

// Nested elements of the same kind look the same, so there is no need to repeat
// the sequence for each.
func TestNestedStyles(t *testing.T) {
	for source, want := range map[string]string{
		"**a <b>b</b>**":           "\x1b[1ma \x1b[0m\x1b[1mb\x1b[0m",
		"**a *b* <i>c</i>**":       "\x1b[1ma \x1b[0m\x1b[1m\x1b[3mb\x1b[0m\x1b[1m \x1b[0m\x1b[1m\x1b[3mc\x1b[0m",
		"<s>~~a~~</s>":             "\x1b[9ma\x1b[0m",
		"<i><b>a <i>b</i></b></i>": "\x1b[3m\x1b[1ma \x1b[0m\x1b[3m\x1b[1mb\x1b[0m",
	} {
		if got := strings.Join(Render(source, Options{Width: 80}), "\n"); got != want {
			t.Errorf("%s: got %q, want %q", source, got, want)
		}
	}
}

func FuzzRender(f *testing.F) {
	f.Add(extended, 20)
	f.Add("<b><a href=x>$\\frac{a}$ \\(x\\)\n\\[\n<li><h1>", 3)
	f.Add(sample, 20)
	f.Add("- a\n\n\t- b\n1) \n<!--\n[a]: <b> 'c'\n\\", 3)
	f.Fuzz(func(t *testing.T, source string, width int) {
		width = 2 + max(width, -width)%100
		for _, line := range Render(source, Options{Width: width, LineBreaks: true}) {
			if strings.ContainsAny(termtext.Strip(line), "\x1b\r\n") {
				t.Fatalf("%q gives %q", source, line)
			}
		}
	})
}

func BenchmarkRenderer(b *testing.B) {
	source := strings.Repeat(sample, 100)
	b.Run("new", func(b *testing.B) {
		b.SetBytes(int64(len(source)))
		b.ReportAllocs()
		for b.Loop() {
			Render(source, Options{Width: 80, Theme: DefaultTheme})
		}
	})
	b.Run("growing", func(b *testing.B) {
		r := Renderer{Options: Options{Width: 80, Theme: DefaultTheme}}
		r.Render(source)
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			r.Render(source[:len(source)-i%50])
		}
	})
}

func TestSelectable(t *testing.T) {
	const source = "A paragraph that is wrapped in the middle\nand has a second line.\n\n" +
		"> Quoted text that is wrapped too.\n\n- An item that needs two lines\n  - nested\n\n" +
		"```sh\ncurl --silent https://example.com/a/long/address\n\necho done\n```\n"
	const want = "A paragraph that is wrapped in the middle and has a second line.\n\n" +
		"Quoted text that is wrapped too.\n\n• An item that needs two lines\n  • nested\n\n" +
		"sh\ncurl --silent https://example.com/a/long/address\n\necho done"
	for width := 12; width < 80; width++ {
		options := Options{Width: width}
		plain := Render(source, options)
		options.Selectable = true
		lines := Render(source, options)
		for i, line := range lines {
			if termtext.Strip(line) != termtext.Strip(plain[i]) {
				t.Fatalf("width %d: line %q, want %q", width, line, plain[i])
			}
		}
		if got := termtext.Unwrap(lines, 0, width); got != want {
			t.Fatalf("width %d:\n%s\nwant\n%s", width, got, want)
		}
	}
}

func TestWindowsPathsKeepTheirBackslashes(t *testing.T) {
	for source, want := range map[string]string{
		`[a](C:\Users\me\.config\_x.go)`:     `C:\Users\me\.config\_x.go`,
		`[a](<C:\Users\me\.config\a b.go>)`:  `C:\Users\me\.config\a b.go`,
		`[a](C:\\Users\\me\\.config\\_x.go)`: `C:\Users\me\.config\_x.go`,
		`[a](https://example.com/\_x)`:       `https://example.com/_x`,
	} {
		if got := Parse(source).Children[0].Children[0].Destination; got != want {
			t.Errorf("%s: %q, want %q", source, got, want)
		}
	}
}
