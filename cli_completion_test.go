package cli_test

import (
	"bytes"
	"context"
	"flag"
	"slices"
	"strings"
	"testing"

	"github.com/adrianliechti/go-cli"
)

func TestCompletion(t *testing.T) {
	var out bytes.Buffer
	app := cli.Command{
		Name: "tool", EnableShellCompletion: true, Writer: &out,
		Before: func(ctx context.Context, c *cli.Command) (context.Context, error) {
			t.Fatal("completion ran a hook")
			return ctx, nil
		},
		Flags: []cli.Flag{
			cli.StringFlag{Name: "server", Required: true},
			cli.BoolFlag{Name: "secret", Hidden: true},
			cli.FlagFunc(func(fs *flag.FlagSet) {
				fs.Func("setup", "", func(s string) error { t.Fatal("completion applied flag"); return nil })
			}),
		},
		Commands: []*cli.Command{
			{Name: "internal", Hidden: true},
			{Name: "docker", Aliases: []string{"d"}, Commands: []*cli.Command{{
				Name:   "create",
				Flags:  []cli.Flag{cli.StringFlag{Name: "file", Aliases: []string{"f"}}},
				Action: func(context.Context, *cli.Command) error { t.Fatal("completion ran action"); return nil },
			}}},
		},
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{""}, "docker d completion help"},
		{[]string{"--se"}, "--server --setup"},
		{[]string{"--setup", "test", "d", "c"}, "create"},
		{[]string{"docker", "create", "--server", "x y", "path", "-"}, "--file -f --server --setup --help -h"},
		{[]string{"d", "create", "-f", ""}, ""},
		{[]string{"docker", "create", "--", "-"}, ""},
		{[]string{"unknown", ""}, ""},
		{[]string{"help", "docker", ""}, "create help"},
		{[]string{"completion", "z"}, "zsh"},
	} {
		out.Reset()
		argv := append([]string{"tool", "completion", "--query", "--"}, tc.args...)
		if err := app.Run(t.Context(), argv); err != nil {
			t.Fatal(err)
		}
		if got := strings.Fields(out.String()); !slices.Equal(got, strings.Fields(tc.want)) {
			t.Errorf("query %q: got %q, want %q", tc.args, got, tc.want)
		}
	}
	for _, shell := range []string{"bash", "zsh"} {
		out.Reset()
		if err := app.Run(t.Context(), []string{"tool", "completion", shell}); err != nil {
			t.Fatal(err)
		}
		if script := out.String(); !strings.Contains(script, "completion --query --") || !strings.Contains(script, "'tool'") || strings.Contains(script, "@fn@") {
			t.Fatalf("invalid script: %s", script)
		}
	}
	if err := app.Run(t.Context(), []string{"tool", "completion", "unsupported"}); err == nil {
		t.Fatal("accepted unsupported shell")
	}
	if len(app.Commands) != 2 {
		t.Fatal("completion changed the original command tree")
	}
}

func TestCompletionPreservesPositionals(t *testing.T) {
	called := false
	app := cli.Command{
		EnableShellCompletion: true,
		Action: func(_ context.Context, c *cli.Command) error {
			called = true
			if !slices.Equal(c.Args(), []string{"run", "completion"}) {
				t.Fatal(c.Args())
			}
			return nil
		},
	}
	if err := app.Run(t.Context(), []string{"app", "run", "completion"}); err != nil || !called {
		t.Fatalf("called=%v err=%v", called, err)
	}
}

func TestDefaultCommandCompletion(t *testing.T) {
	var out bytes.Buffer
	app := cli.Command{
		Name: "tool", DefaultCommand: "run", EnableShellCompletion: true, Writer: &out,
		Flags: []cli.Flag{cli.BoolFlag{Name: "verbose"}},
		Commands: []*cli.Command{
			{Name: "run", Flags: []cli.Flag{cli.StringFlag{Name: "port"}}},
			{Name: "list"},
		},
	}
	for _, tc := range []struct{ args, want string }{
		{"li", "list"},
		{"--", "--verbose --help --port"},
		{"image --po", "--port"},
		{"--port 80 --ve", "--verbose"},
		{"list --po", ""},
		{"-- --po", ""},
	} {
		out.Reset()
		args := append([]string{"completion", "--query", "--"}, strings.Fields(tc.args)...)
		if err := app.RunArgs(t.Context(), args); err != nil || !slices.Equal(strings.Fields(out.String()), strings.Fields(tc.want)) {
			t.Errorf("query %q: output %q, error %v", tc.args, &out, err)
		}
	}
}

func TestCompletionDoesNotInvokePassthrough(t *testing.T) {
	var out bytes.Buffer
	app := cli.Command{
		Writer: &out, EnableShellCompletion: true, SkipFlagParsing: true,
		Action: func(context.Context, *cli.Command) error {
			t.Fatal("completion executed the passthrough action")
			return nil
		},
	}
	if err := app.Run(t.Context(), []string{"app", "completion", "--query", "--", "--"}); err != nil || out.Len() > 0 {
		t.Fatalf("unexpected result %q, %v", &out, err)
	}
}
