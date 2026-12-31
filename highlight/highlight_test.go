package highlight

import (
	"strings"
	"testing"
	"time"
)

var classNames = map[Class]string{
	Comment: "comment", Keyword: "keyword", Type: "type", Function: "function", String: "string",
	Number: "number", Constant: "constant", Variable: "variable", Property: "property", Tag: "tag",
	Meta: "meta", Heading: "heading", Inserted: "inserted", Deleted: "deleted",
}

// Each case lists all tokens except plain ones.
var samples = []struct{ language, code, want string }{
	{"go", "func (s *T) Map(n int) string { return `a\n\\` + \"b\\\"\" } // it's\nx := 0x1F / 2",
		"keyword[func] function[Map] type[int] type[string] keyword[return] string[`a\n\\`] string[\"b\\\"\"] comment[// it's] number[0x1F] number[2]"},
	{"go", "a.type, b.len, 'x', 1.5e-3, 0..10 /* open", "string['x'] number[1.5e-3] number[0] number[10] comment[/* open]"},
	{"js", "const re = /[/'\"]+/g, half = a / b / 2;", "keyword[const] string[/[/'\"]+/g] number[2]"},
	{"js", "`a ${ok ? `b${1}` : {x: 1}} c` + d", "string[`a ] string[`b] number[1] string[`] number[1] string[ c`]"},
	{"js", "`open ${x", "string[`open ]"},
	{"jsx", "return <p className=\"a\" on={() => go(1)}>Don't {n < 2} <br/></p>; const y = 'z'",
		"keyword[return] tag[<p] property[className] string[\"a\"] property[on] function[go] number[1] tag[>] number[2] tag[<br/></p>] keyword[const] string['z']"},
	{"tsx", "const id = <T,>(x: T): Array<string> => x", "keyword[const] type[T] type[T] type[Array] type[string]"},
	{"ts", "class Foo<T> extends Bar { @Input() name?: string }", "keyword[class] type[Foo] type[T] keyword[extends] type[Bar] meta[@Input] type[string]"},
	{"json", `{"a": [1, -2.5, true], "b": "c:d"}`, `property["a"] number[1] number[2.5] constant[true] property["b"] string["c:d"]`},
	{"python", "@app.get\ndef f(self): # don't\n  '''doc\n\"x\"'''\n  return None", "meta[@app] keyword[def] function[f] constant[self] comment[# don't] string['''doc\n\"x\"'''] keyword[return] constant[None]"},
	{"rust", "#[derive(Debug)]\nstruct A<'a> { b: &'a str, c: '\\'' } r#\"x\"y\"# 'z'", "meta[#[derive(Debug)]] keyword[struct] type[A] meta['a] meta['a] type[str] string['\\''] string[r#\"x\"y\"#] string['z']"},
	{"c", "#include <stdio.h>\nint main(void) { char c = '\\n'; }", "meta[#include] string[<stdio.h>] type[int] function[main] type[void] type[char] string['\\n']"},
	{"sql", "SELECT count(*) FROM t WHERE a = 'it''s' -- all", "keyword[SELECT] function[count] keyword[FROM] keyword[WHERE] string['it''s'] comment[-- all]"},
	{"sh", "for f in *.go; do FOO=1 grep -c \"$f\" | wc; done # it's\necho ${#a} a#b 10.0.0.1/8",
		"keyword[for] keyword[in] keyword[do] variable[FOO] number[1] string[\"$f\"] function[wc] keyword[done] comment[# it's] function[echo] variable[${#a}]"},
	{"bash", "cat <<'EOF' > x\nit's\nEOF\nls", "function[cat] string['EOF'] string[it's\n] function[EOF] function[ls]"},
	{"console", "$ ls -l\ntotal 4 it's", "meta[$ ] function[ls]"},
	{"yaml", "a: it's 1 # note\nb:\n  - c: \"x\"\n    d: 3\ne: |\n  text: 'q\n\nf: {g: true}\nurl: http://x/#y",
		"property[a] comment[# note] property[b] property[c] string[\"x\"] property[d] number[3] property[e] meta[|] string[\n  text: 'q] property[f] property[g] constant[true] property[url]"},
	{"toml", "[a.b]\nkey-1 = \"v\" # c\nn = [1,\n  [2]]", "heading[[a.b]] property[key-1] string[\"v\"] comment[# c] property[n] number[1] number[2]"},
	{"html", "<!doctype html><a href=\"x\">it's 1 < 2</a><script>let a = 1</script><style>b { color: #fff }</style>",
		"meta[<!doctype html>] tag[<a] property[href] string[\"x\"] tag[>] tag[</a><script>] keyword[let] number[1] tag[</script><style>b] property[color] number[#fff] tag[</style>]"},
	{"css", "a:hover, .b { margin: 0 auto; --c: var(--d) } @media (x) {}", "tag[a:hover, .b] property[margin] number[0] variable[--c] function[var] variable[--d] keyword[@media]"},
	{"diff", "--- a\n+++ b\n@@ -1 +1 @@\n-x\n+y\n z", "heading[--- a] heading[+++ b] meta[@@ -1 +1 @@] deleted[-x] inserted[+y]"},
	{"md", "# T\n- a `b` [c](d)\n```go\nvar x\n```\nend", "heading[# T] keyword[-] string[`b`] property[[c]] string[(d)] meta[```go] keyword[var] meta[```]"},
	{"ruby", "def a?(b) = @c || :d ? \"x\" : A::B", "keyword[def] function[a?] variable[@c] constant[:d] string[\"x\"] type[A] type[B]"},
	{"dockerfile", "FROM golang:1.2 AS build\nRUN go build ./... # x", "keyword[FROM] number[1.2] keyword[AS] keyword[RUN] comment[# x]"},
	{"make", "all: build\n\tgo test $(X)\nV := 1", "function[all] function[go] function[X] variable[V] number[1]"},
	{"lua", "--[[ a\nb ]] local x = [[y]] -- z", "comment[--[[ a\nb ]]] keyword[local] string[[[y]]] comment[-- z]"},
	{"unknown", "if x", ""},
}

func TestTokenize(t *testing.T) {
	for _, sample := range samples {
		var got []string
		for _, token := range Tokenize(sample.code, sample.language) {
			if token.Class != Plain {
				got = append(got, classNames[token.Class]+"["+token.Text+"]")
			}
		}
		if got := strings.Join(got, " "); got != sample.want {
			t.Errorf("%s %q\n got %s\nwant %s", sample.language, sample.code, got, sample.want)
		}
	}
}

// Code arrives piece by piece, so every prefix has to work in any language.
func TestTokensAddUpToTheCode(t *testing.T) {
	for _, l := range table() {
		name := strings.Fields(l.names)[0]
		for _, sample := range samples {
			for end := range len(sample.code) + 1 {
				check(t, sample.code[:end], name)
			}
		}
	}
}

func FuzzTokenize(f *testing.F) {
	for _, sample := range samples {
		f.Add(sample.code, sample.language)
	}
	f.Fuzz(check)
}

func check(t *testing.T, code, language string) {
	var all strings.Builder
	for _, token := range Tokenize(code, language) {
		all.WriteString(token.Text)
	}
	if all.String() != code {
		t.Fatalf("%s: tokens of %q add up to %q", language, code, all.String())
	}
}

func TestNamesAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, l := range table() {
		for name := range strings.FieldsSeq(l.names) {
			if seen[name] {
				t.Errorf("%q names two languages", name)
			}
			seen[name] = true
		}
	}
	if !Supported("Go") || !Supported(".tsx") || Supported("nope") {
		t.Error("lookup by name, extension or unknown name")
	}
}

func TestRenderStylesEachLine(t *testing.T) {
	got := Render("/* a\n\nb */ x", "go", Theme{Comment: "\x1b[90m"})
	if want := "\x1b[90m/* a\x1b[0m\n\n\x1b[90mb */\x1b[0m x"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRepetitiveCodeStaysFast(t *testing.T) {
	for _, l := range table() {
		name := strings.Fields(l.names)[0]
		for _, piece := range []string{"a", "(", "{", "<", "<a ", "/", "'", "`", "`${", "[", "a:", "a{", "\n", "- ", "# ", "<<A\n", "$", "0."} {
			start := time.Now()
			Tokenize(strings.Repeat(piece, 50_000/len(piece)), name)
			if elapsed := time.Since(start); elapsed > time.Second/2 {
				t.Errorf("%s: repeated %q took %v", name, piece, elapsed)
			}
		}
	}
}
