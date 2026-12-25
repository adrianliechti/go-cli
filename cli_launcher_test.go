package cli_test

import (
	"context"
	"errors"
	"flag"
	"slices"
	"strings"
	"testing"

	"github.com/adrianliechti/go-cli"
)

func TestContainerRun(t *testing.T) {
	one := 1
	env := cli.StringSliceFlag{Name: "env", Aliases: []string{"e"}, NoSplit: true}
	mount := cli.StringSliceFlag{Name: "mount", NoSplit: true}
	const bind = "type=bind,source=.,target=/src,readonly"
	tail := []string{"sh", "-c", "echo $1", "", "--help", "-it", "--", "--rm"}
	app := cli.Command{
		Name: "mytool container", StrictFlagNames: true,
		Commands: []*cli.Command{{
			Name:         "run",
			StopOnNthArg: &one,
			ValidateArgs: cli.MinimumArgs(1),
			Flags: []cli.Flag{
				cli.BoolFlag{Name: "interactive", Aliases: []string{"i"}},
				cli.BoolFlag{Name: "tty", Aliases: []string{"t"}},
				cli.BoolFlag{Name: "rm"},
				cli.StringFlag{Name: "hostname", Aliases: []string{"h"}},
				cli.StringFlag{Name: "publish", Aliases: []string{"p"}},
				cli.StringFlag{Name: "entrypoint"},
				env, mount,
			},
		}},
	}
	args := []string{"run", "--rm", "-itp8080:80", "-h", "guest", "-eA=x,y", "--env=B=a=b", "--mount", bind, "--entrypoint=", "alpine"}
	c, err := app.Parse(append(args, tail...))
	if err != nil {
		t.Fatal(err)
	}
	if c.FullName() != "mytool container run" || !c.Bool("interactive") || !c.Bool("tty") || !c.Bool("rm") {
		t.Fatalf("command or switches lost: %s", c.FullName())
	}
	if c.String("hostname") != "guest" || c.String("publish") != "8080:80" || !c.IsSet("entrypoint") || c.String("entrypoint") != "" {
		t.Fatal("flag values lost")
	}
	if v, ok := env.Lookup(c); !ok || !slices.Equal(v, []string{"A=x,y", "B=a=b"}) {
		t.Fatalf("env = %q, %v", v, ok)
	}
	if v, ok := mount.Lookup(c); !ok || !slices.Equal(v, []string{bind}) {
		t.Fatalf("mount = %q, %v", v, ok)
	}
	if c.Args().First() != "alpine" || !slices.Equal(c.Args().Tail(), tail) || c.ArgsLenAtDash() != -1 {
		t.Fatalf("container arguments = %q, dash = %d", c.Args(), c.ArgsLenAtDash())
	}
	if _, err := app.Parse([]string{"run", "--i", "alpine"}); err == nil {
		t.Fatal("subcommand accepted a long spelling for a short option")
	}
}

func TestStrictFlagNames(t *testing.T) {
	app := cli.Command{
		Name: "run", StrictFlagNames: true,
		Flags: []cli.Flag{
			cli.BoolFlag{Name: "interactive", Aliases: []string{"i"}},
			cli.BoolFlag{Name: "tty", Aliases: []string{"t"}},
			cli.BoolFlag{Name: "it"},
			cli.StringFlag{Name: "env", Aliases: []string{"e"}},
		},
		Action: func(_ context.Context, c *cli.Command) error {
			if !c.Bool("i") || !c.Bool("t") || c.Bool("it") || c.String("env") != "nv" {
				t.Fatal("single dash selected a long flag")
			}
			return nil
		},
	}
	if err := app.RunArgs(t.Context(), []string{"-it", "-env"}); err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{"--i", "--e=private", "-tty"} {
		if err := app.RunArgs(t.Context(), []string{arg}); err == nil || !strings.Contains(err.Error(), "unknown flag") || strings.Contains(err.Error(), "private") {
			t.Errorf("%s: %v", arg, err)
		}
	}
}

func TestShellLauncher(t *testing.T) {
	one := 1
	for _, tc := range []struct {
		args  []string
		flag  string
		value string
		want  []string
	}{
		{[]string{"-c", "echo $1", "bash", "--help", "--", ""}, "c", "echo $1", []string{"bash", "--help", "--", ""}},
		{[]string{"--exec", "printf", "--help", "-c"}, "exec", "printf", []string{"--help", "-c"}},
		{[]string{"--exec=echo", "completion", "--query"}, "exec", "echo", []string{"completion", "--query"}},
		{[]string{"-e", "--help", "--cd", "/tmp"}, "exec", "--help", []string{"--cd", "/tmp"}},
		{[]string{"-veecho", "--", "-v"}, "exec", "echo", []string{"--", "-v"}},
		{[]string{"echo", "--network", "isolated"}, "", "", []string{"echo", "--network", "isolated"}},
	} {
		called := false
		app := shellCommand()
		app.StopOnNthArg = &one
		app.Action = func(_ context.Context, c *cli.Command) error {
			called = true
			if tc.flag != "" && (!c.IsSet(tc.flag) || c.String(tc.flag) != tc.value) {
				t.Errorf("%q: %s = %q", tc.args, tc.flag, c.String(tc.flag))
			}
			if c.ArgsLenAtDash() != -1 || !slices.Equal(c.Args(), tc.want) {
				t.Errorf("%q: args = %q, dash = %d", tc.args, c.Args(), c.ArgsLenAtDash())
			}
			return nil
		}
		if err := app.RunArgs(t.Context(), tc.args); err != nil || !called {
			t.Errorf("%q: called = %v, error = %v", tc.args, called, err)
		}
	}
}

func shellCommand() cli.Command {
	return cli.Command{
		Name:                  "tool shell",
		EnableShellCompletion: true,
		Flags: []cli.Flag{
			cli.BoolFlag{Name: "verbose", Aliases: []string{"v"}},
			cli.StringFlag{Name: "c", StopParsing: true},
			cli.StringFlag{Name: "exec", Aliases: []string{"e"}, StopParsing: true},
		},
	}
}

func TestParseLauncherWithCompletion(t *testing.T) {
	var out strings.Builder
	one := 1
	app := shellCommand()
	app.ArgsUsage = "PROGRAM [ARG...]"
	app.StopOnNthArg = &one
	app.Writer = &out
	args := []string{"printf", "completion", "--help", ""}
	cmd, err := app.Parse(args)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cmd.Args(), args) || out.Len() != 0 {
		t.Fatalf("args = %q, output = %q", cmd.Args(), &out)
	}
	if _, err := app.Parse([]string{"--help"}); !errors.Is(err, flag.ErrHelp) || !strings.Contains(out.String(), "tool shell [flags] PROGRAM [ARG...]") {
		t.Fatalf("error = %v, help = %q", err, &out)
	}
}

func TestStopParsingBoundaries(t *testing.T) {
	var out strings.Builder
	app := shellCommand()
	app.Writer = &out
	app.Action = func(context.Context, *cli.Command) error {
		t.Fatal("unexpected action")
		return nil
	}
	for _, arg := range []string{"-c", "-e", "--exec"} {
		if err := app.RunArgs(t.Context(), []string{arg}); err == nil || !strings.Contains(err.Error(), "tool shell: flag "+arg+" requires a value") {
			t.Errorf("%s: %v", arg, err)
		}
	}
	for _, tc := range []struct{ words, want string }{
		{"--ex", "--exec"},
		{"-c script --", ""},
		{"-eprintf --", ""},
		{"--exec=printf --help --", ""},
	} {
		out.Reset()
		args := append([]string{"completion", "--query", "--"}, strings.Fields(tc.words)...)
		if err := app.RunArgs(t.Context(), args); err != nil || strings.TrimSpace(out.String()) != tc.want {
			t.Errorf("%s: completion = %q, error = %v", tc.words, out.String(), err)
		}
	}
}

func TestParseWithoutRunning(t *testing.T) {
	var out strings.Builder
	never := func(context.Context, *cli.Command) error {
		t.Fatal("Parse called an action or hook")
		return nil
	}
	file := cli.StringFlag{Name: "file", Aliases: []string{"f"}, Required: true}
	app := cli.Command{
		Name: "parent tool", Version: "v1", Writer: &out, EnableShellCompletion: true,
		Flags: []cli.Flag{file},
		Before: func(ctx context.Context, c *cli.Command) (context.Context, error) {
			return ctx, never(ctx, c)
		},
		Commands: []*cli.Command{{
			Name: "build", ValidateArgs: cli.ExactArgs(1), Action: never, After: never,
			Flags: []cli.Flag{cli.StringSliceFlag{Name: "tag", Aliases: []string{"t"}, NoSplit: true}},
		}},
	}
	got, err := app.Parse([]string{"build", ".", "-f-", "-tfirst", "-t", "second"})
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := file.Lookup(got); !ok || v != "-" || got.FullName() != "parent tool build" ||
		!slices.Equal(got.Args(), []string{"."}) || !slices.Equal(got.StringSlice("tag"), []string{"first", "second"}) {
		t.Fatalf("file = %q, tags = %q, command = %s, args = %q", v, got.StringSlice("tag"), got.FullName(), got.Args())
	}
	for _, args := range [][]string{{"build", "."}, {"build", "-f-"}, {"build", "-f-", ".", "."}, {"bad"}} {
		if c, err := app.Parse(args); c != nil || err == nil || errors.Is(err, flag.ErrHelp) {
			t.Errorf("invalid %q: command = %v, error = %v", args, c, err)
		}
	}
	if out.Len() != 0 {
		t.Fatalf("unexpected output %q", &out)
	}
	for _, args := range [][]string{{"build", "--help"}, {"help", "build"}, {"--version"}, {"completion", "bash"}} {
		out.Reset()
		if c, err := app.Parse(args); c != nil || !errors.Is(err, flag.ErrHelp) || out.Len() == 0 {
			t.Errorf("%q: command = %v, error = %v, output = %q", args, c, err, &out)
		}
	}
	if app.FlagSet() != nil || app.Commands[0].FlagSet() != nil {
		t.Fatal("Parse modified the definition")
	}
}

func TestStrictHelp(t *testing.T) {
	var out strings.Builder
	app := cli.Command{
		Name: "build", StrictFlagNames: true, Writer: &out,
		Flags: []cli.Flag{cli.BoolFlag{Name: "verbose", Aliases: []string{"v"}}},
	}
	for _, arg := range []string{"--help", "-h", "-vh", "-vhz"} {
		out.Reset()
		if _, err := app.Parse([]string{arg, "--unknown"}); !errors.Is(err, flag.ErrHelp) || !strings.Contains(out.String(), "Usage:") {
			t.Errorf("%s: error = %v, output = %q", arg, err, &out)
		}
	}
	if _, err := app.Parse([]string{"--unknown", "--help"}); err == nil || errors.Is(err, flag.ErrHelp) {
		t.Error("help hid earlier invalid flag")
	}
	if v, err := app.Parse([]string{"--help=false", "-v"}); err != nil || !v.Bool("verbose") {
		t.Errorf("explicitly disabled help stopped parsing: %v", err)
	}
}
