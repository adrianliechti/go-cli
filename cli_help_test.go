package cli_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/adrianliechti/go-cli"
)

func TestHelp(t *testing.T) {
	var out bytes.Buffer
	app := cli.Command{
		Usage: "work with services", Version: "2.0", Writer: &out,
		Flags: []cli.Flag{
			cli.StringFlag{Name: "cluster", Value: "local", Required: true},
			cli.StringFlag{Name: "key", Value: "sensitive", HideDefault: true},
			cli.BoolFlag{Name: "debug", Hidden: true},
			cli.BoolFlag{Name: "trace", Local: true},
		},
		Before: func(ctx context.Context, c *cli.Command) (context.Context, error) {
			t.Fatal("help ran Before")
			return ctx, nil
		},
		Commands: []*cli.Command{
			{Name: "install", Hidden: true},
			{
				Name: "image", Aliases: []string{"img"}, Category: "Utilities",
				Commands: []*cli.Command{{
					Name: "inspect", Usage: "inspect image", ArgsUsage: "IMAGE", Description: "Look inside a container.",
					Flags: []cli.Flag{
						cli.StringFlag{Name: "format", Aliases: []string{"f"}, Value: "text"},
						cli.IntFlag{Name: "port", DefaultText: "random"},
						cli.StringSliceFlag{Name: "filter"},
						cli.StringFlag{Name: "input", Usage: "read `FILE`"},
					},
					Action: func(context.Context, *cli.Command) error { t.Fatal("help ran action"); return nil },
				}},
			},
		},
	}
	run := func(line string) string {
		t.Helper()
		out.Reset()
		if err := app.Run(t.Context(), strings.Fields(line)); err != nil {
			t.Fatal(err)
		}
		s := out.String()
		for _, private := range []string{"install", "sensitive", "--debug", "secret-input", "\x1b"} {
			if strings.Contains(s, private) {
				t.Fatalf("unexpected %q in %s", private, s)
			}
		}
		return s
	}
	root := run("tool")
	if root != run("tool -h") || root != run("tool help") {
		t.Fatal("inconsistent root help")
	}
	for _, text := range []string{"tool 2.0", "work with services", "Utilities", "image, img", "--cluster string", "(required)", "-v, --version", "--trace"} {
		if !strings.Contains(root, text) {
			t.Errorf("missing %q in %s", text, root)
		}
	}
	sub := run("tool help img inspect")
	if sub != run("tool image inspect --help") || sub != run("tool --key secret-input image inspect -h") {
		t.Fatal("topic and subcommand help differ")
	}
	for _, text := range []string{"tool image inspect [flags] IMAGE", "Look inside", "-f, --format string", "(default: \"text\")", "(default: random)", "--filter string...", "--input FILE", "Global Flags:", "--cluster"} {
		if !strings.Contains(sub, text) {
			t.Errorf("missing %q in %s", text, sub)
		}
	}
	if strings.Contains(sub, "--trace") || strings.Contains(sub, "--version") {
		t.Fatal("local options leaked into child help")
	}
	if got := run("tool -v"); got != "tool 2.0\n" || got != run("tool --version") {
		t.Fatalf("version: %q", got)
	}
	if err := app.Run(t.Context(), []string{"tool", "help", "image", "bad"}); err == nil {
		t.Fatal("unknown help topic was accepted")
	}
}

func TestHiddenBuiltinsAndCustomHelp(t *testing.T) {
	var out bytes.Buffer
	app := cli.Command{
		Name: "app", Version: "dev", HideVersion: true, HideHelpCommand: true, Writer: &out,
		Commands:  []*cli.Command{{Name: "group", Commands: []*cli.Command{{Name: "child"}}}},
		UsageText: "app [custom]",
	}
	if err := cli.ShowAppHelp(&app); err != nil {
		t.Fatal(err)
	}
	if s := out.String(); !strings.Contains(s, "app [custom]") || strings.Contains(s, "--version") || strings.Contains(s, "dev") {
		t.Fatal(s)
	}
	for _, line := range []string{"app --version", "app help", "app group help"} {
		if err := app.Run(t.Context(), strings.Fields(line)); err == nil {
			t.Errorf("accepted hidden builtin: %s", line)
		}
	}
	if err := app.Run(t.Context(), strings.Fields("app group child -h")); err != nil {
		t.Fatal(err)
	}
	app.HideHelp = true
	if err := app.Run(t.Context(), strings.Fields("app group child -h")); err == nil {
		t.Fatal("accepted hidden help flag")
	}
}

func TestDefaultCommandHelp(t *testing.T) {
	var out bytes.Buffer
	app := cli.Command{
		Name: "tool", DefaultCommand: "r", Version: "1.0", Writer: &out,
		Commands: []*cli.Command{{
			Name: "run", Aliases: []string{"r"}, Usage: "start a job",
			Action: func(context.Context, *cli.Command) error {
				t.Fatal("help ran the default action")
				return nil
			},
		}},
	}
	for _, tc := range []struct{ args, want string }{
		{"--help", "run, r (default)"},
		{"help", "tool [command]"},
		{"help r", "tool run [flags]"},
		{"run -h", "tool run [flags]"},
		{"--version", "tool 1.0\n"},
	} {
		out.Reset()
		if err := app.RunArgs(t.Context(), strings.Fields(tc.args)); err != nil || !strings.Contains(out.String(), tc.want) {
			t.Errorf("%q: output %q, error %v", tc.args, &out, err)
		}
	}
	out.Reset()
	app.Commands[0].Hidden = true
	if err := cli.ShowAppHelp(&app); err != nil || strings.Contains(out.String(), "run") {
		t.Errorf("hidden default: output %q, error %v", &out, err)
	}
}

type badWriter struct{}

func (badWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestHelpWriterError(t *testing.T) {
	app := cli.Command{Name: "app", Version: "test", Writer: badWriter{}, EnableShellCompletion: true}
	for _, args := range [][]string{{"-h"}, {"-v"}, {"completion", "bash"}} {
		if err := app.RunArgs(t.Context(), args); !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("lost writer error: %v", err)
		}
		if c, err := app.Parse(args); c != nil || !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("Parse(%q) = %v, %v", args, c, err)
		}
	}
}
