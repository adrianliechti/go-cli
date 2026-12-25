package cli_test

import (
	"context"
	"flag"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/adrianliechti/go-cli"
)

type portNumber uint16

func (p *portNumber) String() string { return strconv.Itoa(int(*p)) }
func (p *portNumber) Set(s string) error {
	v, err := strconv.ParseUint(s, 10, 16)
	if err == nil {
		*p = portNumber(v)
	}
	return err
}

func TestStandardFlags(t *testing.T) {
	std := flag.NewFlagSet("library", flag.ContinueOnError)
	verbose := std.Bool("verbose", false, "verbose logging")
	var port portNumber
	std.Var(&port, "port", "port number")
	var called []string
	app := cli.Command{
		Flags: cli.FromFlagSet(std),
		Commands: []*cli.Command{{
			Name: "serve",
			Flags: []cli.Flag{
				cli.FlagFunc(func(fs *flag.FlagSet) {
					fs.String("address", "localhost", "listen address")
					fs.BoolFunc("trace", "enable tracing", func(s string) error {
						called = append(called, s)
						return nil
					})
				}),
				cli.IntFlag{Name: "limit", Aliases: []string{"n"}},
			},
			Action: func(_ context.Context, c *cli.Command) error {
				fs := c.FlagSet()
				if !fs.Parsed() || fs.Name() != "serve" || fs.NArg() != 1 || fs.Arg(0) != "test" {
					t.Fatalf("invalid standard flag set: %v", fs)
				}
				if !*verbose || !c.Bool("verbose") || c.String("address") != "localhost" || c.IsSet("address") {
					t.Fatal("standard flag defaults or bindings lost")
				}
				if c.Generic("port") != &port || c.Value("port") != &port || port != 8080 {
					t.Fatalf("custom value lost: %v", c.Value("port"))
				}
				if !slices.Equal(called, []string{"true", "false"}) || !c.IsSet("trace") {
					t.Fatalf("calls: %v", called)
				}
				if err := fs.Set("n", "4"); err != nil || c.Int("limit") != 4 || !c.IsSet("limit") {
					t.Fatalf("Set did not update aliases: %v", err)
				}
				var visited []string
				fs.Visit(func(f *flag.Flag) { visited = append(visited, f.Name) })
				if !slices.Equal(visited, []string{"n", "port", "trace", "verbose"}) {
					t.Fatalf("Visit: %v", visited)
				}
				return nil
			},
		}},
	}
	if err := app.Run(t.Context(), []string{"app", "serve", "--trace", "test", "-verbose", "--port", "8080", "--trace=false"}); err != nil {
		t.Fatal(err)
	}
}

func TestOptionOnGoFlagSet(t *testing.T) {
	fs := flag.NewFlagSet("tool", flag.ContinueOnError)
	var ports []int
	f := cli.IntSliceFlag{Name: "port", Aliases: []string{"p"}, Destination: &ports, Value: []int{80}}
	if err := f.Apply(fs); err != nil {
		t.Fatal(err)
	}
	if err := fs.Parse([]string{"--port", "1,2", "-p=3"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ports, []int{1, 2, 3}) || !slices.Equal(f.Value, []int{80}) {
		t.Fatalf("ports %v, defaults %v", ports, f.Value)
	}
	if err := fs.Set("port", "4,nan"); err == nil || !slices.Equal(ports, []int{1, 2, 3}) {
		t.Fatalf("invalid list partially applied: %v, %v", ports, err)
	}
}

func TestShortOptions(t *testing.T) {
	app := cli.Command{
		Flags: []cli.Flag{
			cli.BoolFlag{Name: "verbose", Aliases: []string{"v"}},
			cli.BoolFlag{Name: "q", Value: true},
			cli.StringFlag{Name: "f", Required: true},
			cli.BoolFlag{Name: "vv"},
		},
		Action: func(_ context.Context, c *cli.Command) error {
			if !c.Bool("vv") || !c.Bool("verbose") || c.Count("v") != 3 || c.Bool("q") || !c.IsSet("q") {
				t.Fatal("incorrect boolean option handling")
			}
			if c.String("f") != "a=b" || c.NArg() != 0 {
				t.Fatalf("value=%q args=%v", c.String("f"), c.Args())
			}
			return nil
		},
	}
	for _, last := range [][]string{{"-vf", "a=b"}, {"-vf=a=b"}, {"-vfa=b"}} {
		if err := app.Run(t.Context(), append([]string{"app", "-vv", "-vvq=false"}, last...)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestValueTypes(t *testing.T) {
	var target int
	app := cli.Command{
		Flags: []cli.Flag{
			cli.IntFlag{Name: "n", Value: 9, Destination: &target},
			cli.Int64Flag{Name: "i64"},
			cli.UintFlag{Name: "u"},
			cli.Uint64Flag{Name: "u64"},
			cli.FloatFlag{Name: "rate"},
			cli.TimestampFlag{Name: "at"},
			cli.StringSliceFlag{Name: "arg", NoSplit: true},
			cli.UintSliceFlag{Name: "ids"},
			cli.FloatSliceFlag{Name: "values"},
			cli.StringMapFlag{Name: "env", Value: map[string]string{"A": "ignored"}},
		},
		Action: func(_ context.Context, c *cli.Command) error {
			if target != -2 || c.Int("n") != target || c.Int64("i64") != -1<<40 || c.Uint("u") != 42 || c.Uint64("u64") != 1<<63 || c.Float("rate") != 0.5 {
				t.Fatal("numeric conversion or destination failed")
			}
			if !c.Timestamp("at").Equal(time.Date(2026, 3, 1, 2, 3, 4, 0, time.UTC)) {
				t.Fatal(c.Timestamp("at"))
			}
			if !slices.Equal(c.StringSlice("arg"), []string{"a,b", ""}) || !slices.Equal(c.UintSlice("ids"), []uint{3, 4}) || !slices.Equal(c.FloatSlice("values"), []float64{-2, 4.5}) {
				t.Fatal("wrong list values")
			}
			want := map[string]string{"B": "x=y", "C": "3"}
			if !maps.Equal(c.StringMap("env"), want) {
				t.Fatal(c.StringMap("env"))
			}
			if err := c.Set("env", "B=bad,invalid"); err == nil || !maps.Equal(c.StringMap("env"), want) {
				t.Fatal("invalid map partially applied")
			}
			if c.Value("missing") != nil || c.IsSet("missing") || c.String("missing") != "" || c.Int("rate") != 0 {
				t.Fatal("missing or mismatched flag returned a value")
			}
			return nil
		},
	}
	if err := app.Run(t.Context(), []string{
		"tool", "-n", "-2", "--i64=-1099511627776", "--u", "42", "--u64=9223372036854775808",
		"--rate=.5", "--at=2026-03-01T02:03:04Z", "--arg", "a,b", "--arg=", "--ids=3,4", "--values=-2,4.5",
		"--env=B=x=y,C=2", "--env", "C=3",
	}); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidOptions(t *testing.T) {
	for _, flags := range [][]cli.Flag{
		{cli.StringFlag{}},
		{cli.StringFlag{Name: "-bad"}},
		{cli.StringFlag{Name: "arg", Aliases: []string{"x", "x"}}},
		{cli.StringFlag{Name: "arg", Aliases: []string{"arg"}}},
		{cli.IntFlag{Name: "n"}, cli.StringFlag{Name: "n"}},
		{cli.GenericFlag{Name: "empty"}},
	} {
		app := cli.Command{Flags: flags}
		if err := app.Run(t.Context(), []string{"bad"}); err == nil {
			t.Errorf("accepted invalid declaration %v", flags)
		}
	}
}

func TestImportedDefaultsStayPrivate(t *testing.T) {
	var help strings.Builder
	std := flag.NewFlagSet("library", flag.ContinueOnError)
	std.String("user", "default", "user name")
	app := cli.Command{
		Writer: &help,
		Flags:  cli.FromFlagSet(std),
		Commands: []*cli.Command{{
			Name: "run",
			Action: func(_ context.Context, c *cli.Command) error {
				fs := c.FlagSet()
				if fs.Lookup("user").DefValue != "default" || c.String("user") != "private" {
					t.Fatal("the current value replaced the declared default")
				}
				fs.Usage()
				return nil
			},
		}},
	}
	for _, args := range [][]string{{"app", "--user", "private", "run"}, {"app", "run", "--help"}} {
		help.Reset()
		if err := app.Run(t.Context(), args); err != nil {
			t.Fatal(err)
		}
		if text := help.String(); strings.Contains(text, "private") || !strings.Contains(text, "default") {
			t.Fatalf("unexpected help: %s", text)
		}
	}
}

func TestFreshCustomFlag(t *testing.T) {
	port := cli.Option[portNumber]{Name: "port", Value: 80}
	app := cli.Command{
		Flags: []cli.Flag{port},
		Action: func(_ context.Context, c *cli.Command) error {
			if got := c.Generic("port").String(); got != c.Args().First() {
				t.Fatalf("custom value %s", got)
			}
			if got, ok := port.Lookup(c); !ok || got.String() != c.Args().First() {
				t.Fatalf("port lookup = %d, %v", got, ok)
			}
			return nil
		},
	}
	for _, args := range [][]string{{"app", "--port", "8123", "8123"}, {"app", "80"}} {
		if err := app.Run(t.Context(), args); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOptionLookup(t *testing.T) {
	var dst int
	port := cli.IntFlag{Name: "port", Aliases: []string{"p"}, Value: 80, Destination: &dst}
	debug := cli.BoolFlag{Name: "debug"}
	local := cli.StringFlag{Name: "config", Local: true}
	app := cli.Command{
		Flags: []cli.Flag{port, debug, local},
		Commands: []*cli.Command{{
			Name: "serve",
			Action: func(_ context.Context, c *cli.Command) error {
				if v, ok := port.Lookup(c); !ok || v != 0 || !c.IsSet(port.Name) {
					t.Fatalf("explicit zero = %d, %v", v, ok)
				}
				if v, ok := debug.Lookup(c); !ok || v || c.IsSet(debug.Name) {
					t.Fatalf("default false = %v, %v", v, ok)
				}
				if v, ok := local.Lookup(c); ok || v != "" {
					t.Fatalf("out of scope = %q, %v", v, ok)
				}
				wrong := cli.StringFlag{Name: port.Name}
				if v, ok := wrong.Lookup(c); ok || v != "" {
					t.Fatalf("wrong type = %q, %v", v, ok)
				}
				if err := c.Set("p", "8080"); err != nil {
					return err
				}
				if v, ok := port.Lookup(c.Root()); !ok || v != 8080 || v != dst {
					t.Fatalf("after Set = %d, %v, destination = %d", v, ok, dst)
				}
				return nil
			},
		}},
	}
	if err := app.Run(t.Context(), []string{"app", "serve", "-p0"}); err != nil {
		t.Fatal(err)
	}
}

type portWithGetter struct{ portNumber }

func (p *portWithGetter) Get() any { return p.String() }

func TestOptionLookupWithGetter(t *testing.T) {
	port := cli.Option[portWithGetter]{Name: "port"}
	raw := cli.GenericFlag{Name: "raw", Value: &portWithGetter{}}
	at := cli.TimestampFlag{Name: "at"}
	env := cli.StringMapFlag{Name: "env"}
	app := cli.Command{
		Flags: []cli.Flag{port, raw, at, env},
		Action: func(_ context.Context, c *cli.Command) error {
			if v, ok := port.Lookup(c); !ok || v.portNumber != 443 || c.Value(port.Name) != "443" {
				t.Fatalf("custom flag = %v, %v, getter = %v", v, ok, c.Value(port.Name))
			}
			if v, ok := raw.Lookup(c); !ok || v != raw.Value {
				t.Fatalf("generic flag = %v, %v", v, ok)
			}
			if v, ok := at.Lookup(c); !ok || !v.Equal(time.Unix(0, 0)) {
				t.Fatalf("timestamp = %v, %v", v, ok)
			}
			if v, ok := env.Lookup(c); !ok || !maps.Equal(v, map[string]string{"X": "x", "Y": "y"}) {
				t.Fatalf("map = %v, %v", v, ok)
			}
			return nil
		},
	}
	if err := app.Run(t.Context(), []string{"app", "--port=443", "--at=1970-01-01T00:00:00Z", "--env=X=x,Y=y"}); err != nil {
		t.Fatal(err)
	}
}

func TestUserFlagsOverrideBuiltins(t *testing.T) {
	var out strings.Builder
	app := cli.Command{
		Version: "v2", Writer: &out,
		Flags: []cli.Flag{
			cli.BoolFlag{Name: "verbose", Aliases: []string{"v"}},
			cli.StringFlag{Name: "help"},
			cli.IntSliceFlag{Name: "port"},
		},
		Action: func(_ context.Context, c *cli.Command) error {
			if !c.Bool("verbose") || c.String("help") != "topic" || !slices.Equal(c.IntSlice("port"), []int{80, 443}) {
				t.Fatal("a user-defined flag was overridden")
			}
			return nil
		},
	}
	if err := app.Run(t.Context(), []string{"tool", "-v", "--help", "topic", "--port=80,443"}); err != nil || out.Len() != 0 {
		t.Fatalf("run: %v, output: %q", err, &out)
	}
	if err := app.Run(t.Context(), []string{"tool", "--version"}); err != nil || out.String() != "tool v2\n" {
		t.Fatalf("version: %v, output: %q", err, &out)
	}
}
