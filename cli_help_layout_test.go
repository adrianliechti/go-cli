package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/adrianliechti/go-cli/termtext"
)

func TestLoopHelpLayout(t *testing.T) {
	var out strings.Builder
	cmd := Command{
		Usage: "Loop", HideHelpCommand: true, Writer: &out,
		Flags: []Flag{StringFlag{Name: "kubeconfig", Usage: "path to the kubeconfig file"}},
		Commands: []*Command{
			{Name: "run", Usage: "run cluster container", Flags: []Flag{
				StringFlag{Name: "namespace", Usage: "namespace scope for this request"},
				StringSliceFlag{Name: "port", Aliases: []string{"p"}, Usage: "forward port locally"},
				StringSliceFlag{Name: "volume", Aliases: []string{"v"}, Usage: "sync volume remotely"},
			}},
			{Name: "build", Usage: "build image on cluster"},
		},
	}
	const root = `Loop

Usage:
  loop [command]

Available Commands:
  build  build image on cluster
  run    run cluster container

Flags:
  -h, --help               show help
      --kubeconfig string  path to the kubeconfig file

Use "loop [command] --help" for more information about a command.
`
	const run = `run cluster container

Usage:
  loop run [flags]

Flags:
  -h, --help              show help
      --namespace string  namespace scope for this request
  -p, --port string...    forward port locally
  -v, --volume string...  sync volume remotely

Global Flags:
      --kubeconfig string  path to the kubeconfig file
`
	for _, tc := range []struct{ command, want string }{
		{"loop", root}, {"loop --help", root}, {"loop run -h", run},
	} {
		out.Reset()
		if err := cmd.Run(t.Context(), strings.Fields(tc.command)); err != nil {
			t.Fatal(err)
		}
		if got := out.String(); got != tc.want {
			t.Errorf("%s\ngot:\n%swant:\n%s", tc.command, got, tc.want)
		}
	}
	if cmd.Commands[0].Name != "run" {
		t.Fatal("display order changed the command definitions")
	}
}

func TestHelpWithActionAndSubcommands(t *testing.T) {
	var out strings.Builder
	cmd := Command{
		Name: "loop", Usage: "Loop", Version: "1.2.3", Writer: &out,
		Flags: []Flag{StringFlag{Name: "cluster", Aliases: []string{"c"}}},
		Commands: []*Command{{
			Name: "image", Aliases: []string{"img"}, ArgsUsage: "NAME",
			Action:   func(context.Context, *Command) error { return nil },
			Commands: []*Command{{Name: "inspect"}},
			Flags:    []Flag{StringFlag{Name: "context", Aliases: []string{"ctx", "c"}}},
		}},
	}
	if err := ShowAppHelp(&cmd); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "Loop 1.2.3\n\nUsage:\n") {
		t.Fatal(out.String())
	}
	out.Reset()
	if err := cmd.Run(t.Context(), []string{"loop", "img", "-h"}); err != nil {
		t.Fatal(err)
	}
	const usage = `Usage:
  loop image [flags] NAME
  loop image [command]

Aliases:
  image, img
`
	s := out.String()
	if !strings.HasPrefix(s, usage) || !strings.Contains(s, "-c, --context, --ctx string") ||
		!strings.Contains(s, "Global Flags:\n      --cluster string\n") {
		t.Fatal(s)
	}
}

func TestHelpDescriptionWrapping(t *testing.T) {
	rows := helpRows{{"pod", "    --pod string", "tunnel through an existing pod instead of a dedicated jump pod\nSecond line"}}
	for _, tc := range []struct {
		cols int
		want string
	}{
		{50, `
Flags:
      --pod string  tunnel through an existing pod
                    instead of a dedicated jump
                    pod
                    Second line
`},
		{40, `
Flags:
  --pod string
      tunnel through an existing pod
      instead of a dedicated jump pod
      Second line
`},
	} {
		var b strings.Builder
		rows.write(&b, "Flags", tc.cols)
		if got := b.String(); got != tc.want {
			t.Errorf("width %d\ngot:%swant:%s", tc.cols, got, tc.want)
		}
	}
}

func TestInlineUsageAndCellWidths(t *testing.T) {
	var out strings.Builder
	app := Command{
		Name: "tool run", UsageText: "Usage: tool run [OPTIONS] IMAGE", Writer: &out,
		Flags: []Flag{StringFlag{Name: "name", Usage: "label"}},
	}
	if err := app.RunArgs(t.Context(), []string{"--help"}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "Usage: tool run [OPTIONS] IMAGE\n\nFlags:\n") || !strings.Contains(out.String(), "--name") {
		t.Fatal(out.String())
	}
	out.Reset()
	rows := helpRows{{"a", "東京", "first"}, {"b", "e\u0301", "second"}, {"c", "\x1b[31m👩🏾‍💻\x1b[0m", "third"}}
	rows.write(&out, "Choices", 50)
	lines := strings.Split(termtext.Strip(out.String()), "\n")
	for i, word := range []string{"first", "second", "third"} {
		before, _, ok := strings.Cut(lines[i+2], word)
		if !ok || termtext.Width(before) != 8 {
			t.Fatalf("unaligned %q in %q", word, lines[i+2])
		}
	}
	out.Reset()
	writeWrapped(&out, "東京👩🏾‍💻東京", 2, 6)
	if got := out.String(); got != "東京\n  👩🏾‍💻東\n  京" {
		t.Errorf("unexpected wrap %q", got)
	}
}

func TestTableCellWidths(t *testing.T) {
	var out strings.Builder
	writeTable(&out, []string{"名", "E\nmail"}, [][]string{
		{"👨‍👩‍👧‍👦", "family"},
		{"e\u0301", "x\ty"},
		{"\x1b[31m東京\x1b[0m"},
	})
	lines := strings.Split(strings.TrimSuffix(termtext.Strip(out.String()), "\n"), "\n")
	if len(lines) != 7 {
		t.Fatalf("expected 7 lines, got %q", lines)
	}
	for _, line := range lines {
		if termtext.Width(line) != 17 {
			t.Errorf("table row %q has width %d", line, termtext.Width(line))
		}
	}
}

func TestWrappedHelpKeepsPaddingOutsideStyles(t *testing.T) {
	const red, reset = "\x1b[31m", "\x1b[0m"
	var out strings.Builder
	writeWrapped(&out, red+"日本語\n\nabcde"+reset, 2, 6)
	want := red + "日本" + reset + "\n  " + red + "語" + reset + "\n\n  " + red + "abcd" + reset + "\n  " + red + "e" + reset
	if got := out.String(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
