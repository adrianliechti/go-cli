package cli_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/adrianliechti/go-cli"
)

func TestLoopRun(t *testing.T) {
	var called bool
	app := cli.Command{
		Version: "1.0",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "kubeconfig", Required: true},
		},
		Commands: []*cli.Command{{
			Name: "run", Aliases: []string{"r"},
			Flags: []cli.Flag{
				&cli.StringFlag{Name: "namespace"},
				&cli.StringSliceFlag{Name: "port", Aliases: []string{"p"}},
				&cli.StringSliceFlag{Name: "volume", Aliases: []string{"v"}},
			},
			ValidateArgs: cli.ExactArgs(1),
			Action: func(ctx context.Context, c *cli.Command) error {
				called = true
				if ctx != t.Context() || c.FullName() != "loop run" || c.Root().Name != "loop" {
					t.Fatalf("wrong context or path %q", c.FullName())
				}
				if c.String("kubeconfig") != "dev" || c.Root().String("kubeconfig") != "dev" || !c.Root().IsSet("kubeconfig") {
					t.Fatal("missing global flag")
				}
				if c.String("namespace") != "test" || c.Args().First() != "alpine" || c.Args().Get(1) != "" {
					t.Fatalf("flags or arguments lost: %v", c.Args())
				}
				if got := c.StringSlice("p"); !slices.Equal(got, []string{"8080:80", "443:443", "9000:9000"}) || c.Count("port") != 2 {
					t.Fatalf("ports: %v", got)
				}
				if got := c.StringSlice("volume"); !slices.Equal(got, []string{".:/mnt"}) {
					t.Fatalf("volumes: %v", got)
				}
				return nil
			},
		}},
	}
	argv := []string{"/usr/bin/loop", "r", "-p8080:80", "alpine", "--port=443:443,9000:9000", "-v", ".:/mnt", "--namespace=test", "--kubeconfig", "dev"}
	original := slices.Clone(argv)
	if err := app.Run(t.Context(), argv); err != nil {
		t.Fatal(err)
	}
	if !called || !slices.Equal(original, argv) {
		t.Fatalf("called=%v argv=%q", called, argv)
	}
}

func TestNestedFlags(t *testing.T) {
	app := cli.Command{
		Flags: []cli.Flag{
			cli.StringFlag{Name: "cluster", Aliases: []string{"c"}},
			cli.BoolFlag{Name: "debug", Local: true},
		},
		Commands: []*cli.Command{{
			Name:  "docker",
			Flags: []cli.Flag{cli.StringFlag{Name: "context", Aliases: []string{"c"}}},
			Commands: []*cli.Command{{
				Name:  "create",
				Flags: []cli.Flag{cli.IntFlag{Name: "port", Value: 5432}},
				Action: func(_ context.Context, c *cli.Command) error {
					if c.FullName() != "devkube docker create" || len(c.Lineage()) != 3 {
						t.Fatalf("unexpected command: %s", c.FullName())
					}
					if c.String("cluster") != "local" || c.String("c") != "work" || c.String("context") != "work" {
						t.Fatal("local alias did not shadow the inherited alias")
					}
					if c.Bool("debug") || !c.Root().Bool("debug") || c.IsSet("port") || c.Int("port") != 5432 {
						t.Fatal("unexpected scope or defaults")
					}
					return nil
				},
			}},
		}},
	}
	if err := app.Run(t.Context(), []string{"devkube", "-c", "local", "--debug", "docker", "create", "-cwork"}); err != nil {
		t.Fatal(err)
	}
	if err := app.Run(t.Context(), []string{"devkube", "docker", "create", "--debug"}); err == nil {
		t.Fatal("local flag accepted on grandchild")
	}
}

func TestDefaultCommand(t *testing.T) {
	var calls []string
	app := cli.Command{
		Name: "tool", DefaultCommand: "r",
		Flags:  []cli.Flag{cli.StringFlag{Name: "server"}},
		Action: func(context.Context, *cli.Command) error { return errors.New("ran the parent action") },
		Commands: []*cli.Command{
			{
				Name: "run", Aliases: []string{"r"},
				Flags: []cli.Flag{cli.StringFlag{Name: "port", Aliases: []string{"p"}}},
				Action: func(_ context.Context, c *cli.Command) error {
					calls = append(calls, c.FullName())
					return nil
				},
			},
			{Name: "list", Aliases: []string{"ls"}},
		},
	}
	if err := app.RunArgs(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		words        []string
		command      string
		args         []string
		server, port string
		dash         int
	}{
		{nil, "run", nil, "", "", -1},
		{[]string{"--server", "list"}, "run", nil, "list", "", -1},
		{[]string{"image", "ls", "--port=80"}, "run", []string{"image", "ls"}, "", "80", -1},
		{[]string{"--server=dev", "-p80", "image"}, "run", []string{"image"}, "dev", "80", -1},
		{[]string{"--", "ls", "--help", ""}, "run", []string{"ls", "--help", ""}, "", "", 0},
		{[]string{"run", "image"}, "run", []string{"image"}, "", "", -1},
		{[]string{"--server", "dev", "list"}, "list", nil, "dev", "", -1},
		{[]string{"ls", "image"}, "list", []string{"image"}, "", "", -1},
	} {
		original := slices.Clone(tc.words)
		c, err := app.Parse(tc.words)
		if err != nil {
			t.Errorf("%q: %v", tc.words, err)
			continue
		}
		if c.FullName() != "tool "+tc.command || !slices.Equal(c.Args(), tc.args) || c.ArgsLenAtDash() != tc.dash ||
			c.String("server") != tc.server || c.String("port") != tc.port {
			t.Errorf("%q: got %s with args %q, dash %d, server %q, port %q", tc.words,
				c.FullName(), c.Args(), c.ArgsLenAtDash(), c.String("server"), c.String("port"))
		}
		if !slices.Equal(original, tc.words) {
			t.Errorf("changed arguments from %q to %q", original, tc.words)
		}
	}
	if !slices.Equal(calls, []string{"tool run"}) {
		t.Fatalf("unexpected actions: %q", calls)
	}
}

func TestNestedDefaultCommand(t *testing.T) {
	var calls []string
	before := func(ctx context.Context, c *cli.Command) (context.Context, error) {
		calls = append(calls, c.Name)
		return ctx, nil
	}
	app := cli.Command{
		DefaultCommand: "image", Before: before,
		Commands: []*cli.Command{{
			Name: "image", DefaultCommand: "show", Before: before,
			Commands: []*cli.Command{{
				Name: "show", ValidateArgs: cli.ExactArgs(1),
				Action: func(_ context.Context, c *cli.Command) error {
					calls = append(calls, c.FullName(), c.Args().First())
					return nil
				},
			}},
		}},
	}
	if err := app.Run(t.Context(), []string{"tool"}); err == nil || !strings.Contains(err.Error(), "tool image show: expected 1 argument") || len(calls) != 0 {
		t.Fatalf("validation: %v, calls %q", err, calls)
	}
	for _, words := range [][]string{{"alpine"}, {"show", "alpine"}, {"image", "alpine"}} {
		calls = nil
		if err := app.Run(t.Context(), append([]string{"tool"}, words...)); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(calls, []string{"tool", "image", "tool image show", "alpine"}) {
			t.Errorf("%q: calls %q", words, calls)
		}
	}
}

func TestDefaultCommandFlags(t *testing.T) {
	app := cli.Command{
		Name: "tool", DefaultCommand: "run",
		Flags: []cli.Flag{
			cli.BoolFlag{Name: "verbose", Aliases: []string{"v"}},
			cli.BoolFlag{Name: "local", Local: true},
			cli.BoolFlag{Name: "parent", ActionOnly: true},
			cli.StringFlag{Name: "server"},
		},
		Commands: []*cli.Command{{
			Name:  "run",
			Flags: []cli.Flag{cli.IntFlag{Name: "port", Aliases: []string{"p"}, Required: true}},
		}},
	}
	cmd, err := app.Parse([]string{"--local", "-vp80", "--server", "dev"})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Count("verbose") != 1 || !cmd.Root().Bool("local") || cmd.Bool("local") ||
		cmd.Int("port") != 80 || cmd.Root().String("server") != "dev" {
		t.Fatal("lost flag scope or parsed the short group twice")
	}
	for _, tc := range []struct{ args, want string }{
		{"", "tool run: required flag --port"},
		{"--server", "tool: flag --server requires a value"},
		{"--port", "tool run: flag --port requires a value"},
		{"--unknown", "tool run: unknown flag"},
		{"--parent", "cannot be used with subcommand"},
	} {
		if _, err := app.Parse(strings.Fields(tc.args)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: %v, want %q", tc.args, err, tc.want)
		}
	}
}

func TestDefaultCommandConfiguration(t *testing.T) {
	app := cli.Command{Name: "tool", DefaultCommand: "missing"}
	if _, err := app.Parse(nil); err == nil || !strings.Contains(err.Error(), `unknown default command "missing"`) {
		t.Fatalf("missing default: %v", err)
	}
	app.DefaultCommand = "tool"
	app.Commands = []*cli.Command{&app}
	if _, err := app.Parse(nil); err == nil || !strings.Contains(err.Error(), "cyclic default command") {
		t.Fatalf("cyclic default: %v", err)
	}
}

func TestForwardRemoteCommand(t *testing.T) {
	app := cli.Command{
		Name:  "mole",
		Flags: []cli.Flag{cli.StringFlag{Name: "server"}},
		Commands: []*cli.Command{{
			Name: "ssh",
			Flags: []cli.Flag{
				cli.DurationFlag{Name: "duration", Value: 15 * time.Minute},
				cli.BoolFlag{Name: "keep"},
			},
			Action: func(_ context.Context, c *cli.Command) error {
				if !c.Bool("keep") || c.Duration("duration") != time.Hour || c.String("server") != "host" {
					t.Fatal("local or global options missing")
				}
				want := []string{"machine", "echo", "-n", "--server", "--help", "--", ""}
				a := c.Args()
				if c.ArgsLenAtDash() != 1 || !a.Present() || c.NArg() != len(want) || !slices.Equal(a.Slice(), want) {
					t.Fatalf("dash=%d args=%q", c.ArgsLenAtDash(), a)
				}
				a.Slice()[0] = "changed"
				a.Tail()[0] = "changed"
				if a.Get(-1) != "" || a.Get(a.Len()) != "" || !slices.Equal(a, want) {
					t.Fatal("Args accessors modified the command")
				}
				return nil
			},
		}},
	}
	err := app.Run(t.Context(), []string{"mole", "--server=host", "ssh", "machine", "--keep", "--duration", "1h", "--", "echo", "-n", "--server", "--help", "--", ""})
	if err != nil {
		t.Fatal(err)
	}
}

func TestParsingBoundaries(t *testing.T) {
	one := 1
	for _, tc := range []struct {
		name  string
		words []string
		want  []string
		value string
		skip  bool
		stop  *int
		dash  int
	}{
		{"positional dash", []string{"-", "--name", "n", ""}, []string{"-", ""}, "n", false, nil, -1},
		{"dash as value", []string{"--name", "--", "x", "-name=ok"}, []string{"x"}, "ok", false, nil, -1},
		{"end of options", []string{"--", "--name", "x"}, []string{"--name", "x"}, "", false, nil, 0},
		{"end only", []string{"x", "--"}, []string{"x"}, "", false, nil, 1},
		{"passthrough", []string{"--", "-h", "--name", "x"}, []string{"--", "-h", "--name", "x"}, "", true, nil, -1},
		{"stop", []string{"--name", "n", "cmd", "-h", "--name=x"}, []string{"cmd", "-h", "--name=x"}, "n", false, &one, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			app := cli.Command{
				Flags:           []cli.Flag{cli.StringFlag{Name: "name"}},
				SkipFlagParsing: tc.skip, StopOnNthArg: tc.stop,
				Action: func(_ context.Context, c *cli.Command) error {
					called = true
					if c.String("name") != tc.value || c.ArgsLenAtDash() != tc.dash || !slices.Equal(c.Args(), tc.want) {
						t.Fatalf("value %q, dash %d, args %q", c.String("name"), c.ArgsLenAtDash(), c.Args())
					}
					return nil
				},
			}
			if err := app.Run(t.Context(), append([]string{"tool"}, tc.words...)); err != nil || !called {
				t.Fatalf("called=%v err=%v", called, err)
			}
		})
	}
}

func TestCommandLifecycle(t *testing.T) {
	type key struct{}
	var events []string
	before := func(ctx context.Context, c *cli.Command) (context.Context, error) {
		events = append(events, "before "+c.Name)
		return context.WithValue(ctx, key{}, c.Name), nil
	}
	fail := errors.New("action failed")
	cleanup := errors.New("cleanup failed")
	after := func(ctx context.Context, c *cli.Command) error {
		events = append(events, "after "+ctx.Value(key{}).(string))
		if c == c.Root() {
			return cleanup
		}
		return nil
	}
	app := cli.Command{
		Before: before, After: after,
		Commands: []*cli.Command{{
			Name: "build", Before: before, After: after, ValidateArgs: cli.ExactArgs(2),
			Action: func(ctx context.Context, c *cli.Command) error {
				events = append(events, "action "+ctx.Value(key{}).(string))
				return fail
			},
		}},
	}
	if err := app.Run(t.Context(), []string{"devkube", "build", "demo"}); err == nil || len(events) != 0 {
		t.Fatalf("expected validation before hooks, got %v, %v", err, events)
	}
	err := app.Run(t.Context(), []string{"devkube", "build", "demo", "."})
	if !errors.Is(err, fail) || !errors.Is(err, cleanup) {
		t.Fatal(err)
	}
	want := []string{"before devkube", "before build", "action build", "after build", "after devkube"}
	if !slices.Equal(events, want) {
		t.Fatalf("hook order %q", events)
	}
}

func TestConcurrentRuns(t *testing.T) {
	flag := &cli.StringSliceFlag{Name: "namespace", Value: []string{"default"}}
	app := cli.Command{
		Flags: []cli.Flag{flag},
		Commands: []*cli.Command{{
			Name: "connect",
			Action: func(_ context.Context, c *cli.Command) error {
				want := c.Args().First()
				got, ok := flag.Lookup(c)
				if !ok || len(got) != 1 || got[0] != want || c.IsSet(flag.Name) != (want != "default") {
					return fmt.Errorf("wanted %s, got %v", want, got)
				}
				got[0] = "changed"
				return nil
			},
		}},
	}
	for i := range 24 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			ns := fmt.Sprint(i)
			if err := app.Run(t.Context(), []string{"loop", "connect", "--namespace", ns, ns}); err != nil {
				t.Fatal(err)
			}
			if err := app.Run(t.Context(), []string{"loop", "connect", "default"}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestUsageErrors(t *testing.T) {
	var out bytes.Buffer
	app := cli.Command{
		Suggest: true, Writer: &out, ErrWriter: &out,
		Commands: []*cli.Command{{
			Name: "load", Flags: []cli.Flag{
				cli.IntFlag{Name: "port"},
				cli.StringFlag{Name: "image", Required: true},
				cli.BoolFlag{Name: "secret", Hidden: true},
			},
			Action: func(context.Context, *cli.Command) error { t.Fatal("unexpected action"); return nil },
		}, {Name: "install", Hidden: true}},
	}
	for _, tc := range []struct{ words, want string }{
		{"devkube lod", "Did you mean \"load\"?"},
		{"devkube load --poot", "Did you mean \"--port\"?"},
		{"devkube load --port abc", "invalid value"},
		{"devkube load --port", "requires a value"},
		{"devkube load", "required flag --image"},
		{"devkube load --secre", "unknown flag"},
		{"devkube instll", "unknown command"},
	} {
		err := app.Run(t.Context(), strings.Fields(tc.words))
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "install") {
			t.Errorf("%s: %v", tc.words, err)
		}
	}
	if out.Len() != 0 {
		t.Fatalf("unexpected output: %s", &out)
	}
}

func BenchmarkRun(b *testing.B) {
	app := cli.Command{
		Writer: io.Discard,
		Flags:  []cli.Flag{cli.StringFlag{Name: "kubeconfig"}},
		Commands: []*cli.Command{{
			Name: "run",
			Flags: []cli.Flag{
				cli.StringFlag{Name: "namespace"},
				cli.StringSliceFlag{Name: "port", Aliases: []string{"p"}},
				cli.StringSliceFlag{Name: "volume", Aliases: []string{"v"}},
			},
			Action: func(_ context.Context, c *cli.Command) error {
				_ = c.String("kubeconfig")
				_ = c.StringSlice("port")
				_ = c.StringSlice("volume")
				return nil
			},
		}},
	}
	args := strings.Fields("loop --kubeconfig k run alpine -p 80:80 -p 8080:80 -v a:b --namespace=test")
	b.ReportAllocs()
	for b.Loop() {
		if err := app.Run(b.Context(), args); err != nil {
			b.Fatal(err)
		}
	}
}

func TestCommandConfiguration(t *testing.T) {
	for _, commands := range [][]*cli.Command{
		{nil},
		{{Name: ""}},
		{{Name: "a", Aliases: []string{"a"}}},
		{{Name: "a", Aliases: []string{"alias"}}, {Name: "alias"}},
	} {
		app := cli.Command{Commands: commands, Writer: io.Discard}
		if err := app.Run(t.Context(), []string{"tool"}); err == nil {
			t.Errorf("accepted ambiguous or missing command: %+v", commands)
		}
	}
}

func TestLocalRequiredFlagAndActionOnParent(t *testing.T) {
	var calls []string
	record := func(ctx context.Context, c *cli.Command) error {
		calls = append(calls, c.FullName())
		return nil
	}
	app := cli.Command{
		Name:     "tool",
		Flags:    []cli.Flag{cli.StringFlag{Name: "local", Required: true, Local: true}},
		Action:   record,
		Commands: []*cli.Command{{Name: "child", Action: record}},
	}
	if err := app.Run(t.Context(), nil); err == nil {
		t.Fatal("missing required flag")
	}
	if err := app.Run(t.Context(), []string{"tool", "--local="}); err != nil {
		t.Fatal(err)
	}
	if err := app.Run(t.Context(), []string{"tool", "child"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(calls, []string{"tool", "tool child"}) {
		t.Fatal(calls)
	}
}

func TestBeforeFailureRunsParentCleanup(t *testing.T) {
	fail := errors.New("before failed")
	var cleaned bool
	app := cli.Command{
		After: func(context.Context, *cli.Command) error {
			cleaned = true
			return nil
		},
		Commands: []*cli.Command{{
			Name:   "child",
			Before: func(ctx context.Context, c *cli.Command) (context.Context, error) { return nil, fail },
			Action: func(context.Context, *cli.Command) error { t.Fatal("unexpected action"); return nil },
		}},
	}
	if err := app.Run(t.Context(), []string{"tool", "child"}); !errors.Is(err, fail) || !cleaned {
		t.Fatalf("error=%v, cleaned=%v", err, cleaned)
	}
}

func TestArgumentChecks(t *testing.T) {
	for _, tc := range []struct {
		check func(cli.Args) error
		valid []int
	}{
		{cli.ExactArgs(1), []int{1}},
		{cli.MinimumArgs(1), []int{1, 2}},
		{cli.MaximumArgs(1), []int{0, 1}},
	} {
		for n := range 3 {
			if ok := tc.check(make(cli.Args, n)) == nil; ok != slices.Contains(tc.valid, n) {
				t.Errorf("%v for argument count %d (want %v)", ok, n, tc.valid)
			}
		}
	}
}
