package cli

import (
	"context"
	"strings"
	"testing"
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
