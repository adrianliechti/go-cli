package cli_test

import (
	"context"
	"errors"
	"flag"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/adrianliechti/go-cli"
)

func TestActionOnly(t *testing.T) {
	var out strings.Builder
	app := cli.Command{
		Name: "exec", Writer: &out, EnableShellCompletion: true,
		Flags: []cli.Flag{
			cli.BoolFlag{Name: "ephemeral", Aliases: []string{"e"}, ActionOnly: true},
			cli.BoolFlag{Name: "json", Aliases: []string{"j"}},
			cli.StringFlag{Name: "agent", Aliases: []string{"a"}, ActionOnly: true},
			cli.BoolFlag{Name: "debug", Local: true},
		},
		Action:   func(context.Context, *cli.Command) error { return nil },
		Commands: []*cli.Command{{Name: "resume", Aliases: []string{"r"}, Flags: []cli.Flag{cli.BoolFlag{Name: "last"}}}},
	}
	for _, args := range []string{"--ephemeral resume", "-je r", "-ej resume", "-acodex r", "--agent= resume", "--ephemeral=false resume"} {
		if _, err := app.Parse(strings.Fields(args)); err == nil || !strings.Contains(err.Error(), "cannot be used with subcommand") {
			t.Errorf("%q: %v", args, err)
		}
	}
	if _, err := app.Parse([]string{"resume", "-e"}); err == nil || !strings.Contains(err.Error(), "unknown flag") {
		t.Errorf("child accepted action flag: %v", err)
	}
	c, err := app.Parse([]string{"--debug", "-j", "r", "--last"})
	if err != nil || c.Name != "resume" || !c.Bool("json") || !c.Bool("last") || !c.Root().Bool("debug") || c.FlagSet().Lookup("agent") != nil {
		t.Fatalf("regular or local flag changed: %v", err)
	}
	c, err = app.Parse([]string{"-ej", "--", "resume"})
	if err != nil || c.Name != "exec" || !c.Bool("ephemeral") || !c.Bool("json") || c.Args().First() != "resume" {
		t.Fatalf("escaped positional: %v", err)
	}
	for _, tc := range []struct{ args, want string }{
		{"-j re", "resume"},
		{"-e re", ""},
		{"-je --js", "--json"},
		{"-e r --la", ""},
		{"r --la", "--last"},
		{"r --ep", ""},
	} {
		out.Reset()
		args := append([]string{"completion", "--query", "--"}, strings.Fields(tc.args)...)
		if err := app.RunArgs(t.Context(), args); err != nil || strings.TrimSpace(out.String()) != tc.want {
			t.Errorf("completion %q = %q, %v", tc.args, out.String(), err)
		}
	}
}

func TestEnvVarPrecedence(t *testing.T) {
	t.Setenv("CLI_TEST_TOKEN", "secret")
	t.Setenv("CLI_TEST_DEBUG", "true")
	t.Setenv("CLI_TEST_PORT", "09090")
	t.Setenv("CLI_TEST_PATHS", "a,b")
	t.Setenv("CLI_TEST_PAIRS", "x=a,y=b")
	token := cli.StringFlag{Name: "token", Aliases: []string{"t"}, EnvVar: "CLI_TEST_TOKEN", Required: true}
	port := cli.Option[portNumber]{Name: "port", EnvVar: "CLI_TEST_PORT"}
	var debug bool
	app := cli.Command{
		Name: "app", Flags: []cli.Flag{token},
		Commands: []*cli.Command{{Name: "serve", Flags: []cli.Flag{
			cli.BoolFlag{Name: "debug", EnvVar: "CLI_TEST_DEBUG", Destination: &debug},
			cli.StringSliceFlag{Name: "paths", EnvVar: "CLI_TEST_PATHS", Value: []string{"default"}},
			cli.StringMapFlag{Name: "pairs", EnvVar: "CLI_TEST_PAIRS"},
			port,
		}}},
	}
	c, err := app.Parse([]string{"serve"})
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := token.Lookup(c); !ok || v != "secret" || c.Root().String("token") != v || c.IsSet("t") || c.Count("token") != 0 || c.FlagSet().NFlag() != 0 {
		t.Error("inherited environment value missing or counted as a command-line flag")
	}
	if v, ok := port.Lookup(c); !ok || v != 9090 || !debug || !slices.Equal(c.StringSlice("paths"), []string{"a", "b"}) || !maps.Equal(c.StringMap("pairs"), map[string]string{"x": "a", "y": "b"}) {
		t.Error("typed environment values parsed incorrectly")
	}
	if err := c.Set("paths", "new"); err != nil || !slices.Equal(c.StringSlice("paths"), []string{"new"}) {
		t.Errorf("Set appended to environment: %v", err)
	}
	if err := c.Set("pairs", "k=v"); err != nil || !maps.Equal(c.StringMap("pairs"), map[string]string{"k": "v"}) {
		t.Errorf("Set merged with environment: %v", err)
	}
	t.Setenv("CLI_TEST_PORT", "invalid")
	c, err = app.Parse([]string{"-t=", "serve", "--debug=false", "--port=0", "--paths=one", "--paths=two", "--pairs=c=d"})
	if err != nil {
		t.Fatal(err)
	}
	if !c.IsSet("token") || c.String("token") != "" || debug || !slices.Equal(c.StringSlice("paths"), []string{"one", "two"}) || !maps.Equal(c.StringMap("pairs"), map[string]string{"c": "d"}) {
		t.Error("explicit values did not replace the environment")
	}
	t.Setenv("CLI_TEST_TOKEN", "")
	c, err = app.Parse([]string{"serve", "--port=0"})
	if err != nil || c.String("token") != "" || c.IsSet("token") {
		t.Errorf("empty environment value: %v", err)
	}
}

func TestEnvVarHelpAndErrors(t *testing.T) {
	const secret = "sensitive-input"
	t.Setenv("CLI_TEST_TOKEN", secret)
	t.Setenv("CLI_TEST_BAD", secret)
	var out strings.Builder
	app := cli.Command{
		Name: "app", Writer: &out, ErrWriter: &out, EnableShellCompletion: true, Version: "1",
		Flags: []cli.Flag{cli.StringFlag{Name: "token", EnvVar: "CLI_TEST_TOKEN", Value: "fallback"}},
		Commands: []*cli.Command{
			{Name: "serve", Flags: []cli.Flag{cli.StringMapFlag{Name: "labels", EnvVar: "CLI_TEST_BAD"}}},
			{Name: "list"},
		},
	}
	if _, err := app.Parse([]string{"serve"}); err == nil || !strings.Contains(err.Error(), "CLI_TEST_BAD") || !strings.Contains(err.Error(), "--labels") || strings.Contains(err.Error(), secret) {
		t.Errorf("bad environment error: %v", err)
	}
	c, err := app.Parse([]string{"list"})
	if err != nil || c.String("token") != secret || c.FlagSet().Lookup("token").DefValue != "fallback" {
		t.Fatalf("other command: %v", err)
	}
	if err := cli.ShowCommandHelp(c); err != nil {
		t.Fatal(err)
	}
	c.FlagSet().PrintDefaults()
	for _, args := range []string{"--help", "serve --help", "help serve", "--version", "completion --query -- serve --"} {
		if _, err := app.Parse(strings.Fields(args)); !errors.Is(err, flag.ErrHelp) {
			t.Errorf("%q: %v", args, err)
		}
	}
	if output := out.String(); strings.Contains(output, secret) || !strings.Contains(output, "CLI_TEST_TOKEN") || !strings.Contains(output, "CLI_TEST_BAD") {
		t.Fatal("help or completion exposed a value or omitted a variable name")
	}
}

func TestEnvVarSharedValueHelp(t *testing.T) {
	var value csvList
	var out strings.Builder
	t.Setenv("CLI_TEST_VALUE", "sensitive-input")
	app := cli.Command{Name: "shared", Writer: &out, Flags: []cli.Flag{cli.GenericFlag{Name: "value", Value: &value, EnvVar: "CLI_TEST_VALUE"}}}
	if _, err := app.Parse(nil); err != nil || len(value) != 1 {
		t.Fatal(err)
	}
	if err := cli.ShowCommandHelp(&app); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "sensitive-input") {
		t.Error("a previous environment value appeared in help")
	}
}
