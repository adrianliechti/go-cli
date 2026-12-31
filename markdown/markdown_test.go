package markdown

import (
	"slices"
	"strings"
	"testing"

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
	const want = `# A b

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

<b>ref</b> [image]
alt (x.png)`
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

func FuzzRender(f *testing.F) {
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
