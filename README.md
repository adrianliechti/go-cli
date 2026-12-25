# go-cli

Build command-line tools with nested commands, Go flags, and interactive prompts.
Requires Go 1.25 or later and uses `golang.org/x/term`, `golang.org/x/sys`,
and `golang.org/x/text`.

```go
package main

import (
    "context"
    "fmt"
    "os"

    "github.com/adrianliechti/go-cli"
)

func main() {
    namespace := cli.StringFlag{Name: "namespace", Value: "default", Usage: "target namespace"}
    app := cli.Command{
        Name: "cluster",
        Usage: "Manage containers",
        Suggest: true,
        Flags: []cli.Flag{namespace},
        Commands: []*cli.Command{{
            Name: "run",
            Usage: "Start a container",
            ArgsUsage: "IMAGE",
            ValidateArgs: cli.ExactArgs(1),
            Flags: []cli.Flag{
                cli.StringSliceFlag{Name: "port", Aliases: []string{"p"}, Usage: "forward a port"},
            },
            Action: func(ctx context.Context, cmd *cli.Command) error {
                ns, _ := namespace.Lookup(cmd)
                _, err := fmt.Fprintln(cmd.Writer, ns, cmd.Args().First(), cmd.StringSlice("port"))
                return err
            },
        }},
    }
    if err := app.Run(context.Background(), os.Args); err != nil {
        cli.Fatal(err)
    }
}
```

```console
$ cluster run alpine -p8080:80 --namespace dev -p 9090:90
dev alpine [8080:80 9090:90]
```

Run `go run ./cmd/demo --help` to inspect the interactive demo. Use
`go run ./cmd/demo --light` to try it in a terminal, or add `--multi` to pick
more than one color.

## Commands and flags

- Pass the full argument vector to `Run`. If `Name` is empty, the executable
  supplies the name. `Run` returns errors to the caller. Help and version
  requests write to `Writer` and skip hooks and actions. Use `RunArgs(ctx, args)`
  if the caller already consumed the executable or subcommand name.
- Parent flags work before or after a subcommand. Use `Local: true` for a
  flag that only the parent reads, for example in its `Before` hook. Use
  `ActionOnly: true` for a flag that applies only when the parent runs its
  own action. An action-only `--ephemeral` on `exec` is rejected on either
  side of `resume` and omitted from `exec resume --help`.
- `namespace.Lookup(cmd)` looks up the flag by name and returns `(string, bool)`.
  The declaration supplies the type. The boolean is true for defaults and
  explicit zero values, and false for a missing flag or a type mismatch.
- Flags can follow positional arguments. Exact names like `-port` take
  precedence over grouped short options like `-vvp8080`. Use `--keep=false`
  to turn off a boolean.
- Slice and map flags accept repeated occurrences and comma-separated values.
  The first occurrence replaces the default. Set `NoSplit: true` for literal
  commas. Map entries use `key=value`.
- Set `EnvVar` to read a default at invocation time, for example
  `cli.StringFlag{Name: "token", EnvVar: "APP_TOKEN"}`. An explicit flag
  (including `--token=`) wins over the environment, then `Value` supplies
  the fallback. Only the selected command's flags and inherited flags read
  the environment. Help and conversion errors show the variable name and
  omit its contents.
- `IsSet` and `Count` track explicit flags across all aliases. Environment
  defaults leave both at zero. `Required` accepts an explicit flag or a
  present environment variable, including an empty string or `false`.
- `--` ends option parsing. The remaining words appear unchanged in `cmd.Args()`.
  `cmd.ArgsLenAtDash()` gives the split index, or -1 when no separator was used.
- Use `ValidateArgs` with `ExactArgs`, `MinimumArgs`, `MaximumArgs`, or your own
  check. `Before` runs from root to leaf and can pass a new context down.
  `After` runs in reverse order, including when the action fails.
- `--help`, `-h`, and `help <command>` use the command tree. A non-empty
  `Version` enables `--version` and `-v` where those names are available.

## Launching another program

For a Docker-style `run` command, stop parsing after the image. This keeps
options such as `--help` and `--` in the container's argument list.

```go
one := 1
run := cli.Command{
    Name: "cluster run",
    StrictFlagNames: true,
    StopOnNthArg: &one,
    ValidateArgs: cli.MinimumArgs(1),
    Flags: []cli.Flag{
        cli.BoolFlag{Name: "interactive", Aliases: []string{"i"}},
        cli.BoolFlag{Name: "tty", Aliases: []string{"t"}},
        cli.StringSliceFlag{Name: "env", Aliases: []string{"e"}, NoSplit: true},
    },
}
cmd, err := run.Parse([]string{"-it", "-eA=x,y", "alpine", "ls", "--help"})
if err != nil {
    return err
}
fmt.Println(cmd.StringSlice("env")) // [A=x,y]
fmt.Println(cmd.Args().First())    // alpine
fmt.Println(cmd.Args().Tail())     // [ls --help]
```

`Parse(args)` takes arguments without the executable name. It returns the
selected command after validation and skips hooks and actions. A successful
help, version, or completion request writes to `Writer` and returns
`nil, flag.ErrHelp`. The caller controls dispatch and exit status.

`StrictFlagNames` applies to the command and its children. It reserves a single
dash for short flags and groups such as `-it`, and requires two dashes for long
flags. A bare built-in `-h` or `--help` stops parsing immediately.

For a shell launcher, set `StopParsing: true` on a flag such as
`cli.StringFlag{Name: "exec", Aliases: []string{"e"}, StopParsing: true}`.
With `--exec printf --help`, the flag value is `printf` and `cmd.Args()` contains
only `--help`. For a subcommand with its own parser, set `SkipFlagParsing: true`
and pass `cmd.Args()` through unchanged. Use `cmd.FullName()` in its help.

## Help

Use `Usage` for the short summary, `Description` for additional detail, and
`ArgsUsage` for positional arguments. For example, `ArgsUsage: "IMAGE"` gives
`cluster run [flags] IMAGE` in the example above. Use `UsageText` to replace
the generated usage lines. Begin it with `Usage:` to supply the heading on\nthe same line, for example `Usage: tool run [OPTIONS] IMAGE`.

Help lists commands and flags alphabetically within each section. Inherited
flags appear under **Global Flags**. Descriptions wrap to the terminal width
and move below the labels on narrow screens. Redirected output uses 80 columns.

## Interactive prompts

`Input`, `Confirm`, `Text`, `File`, `Select`, and `MultiSelect` use the
terminal directly. Ctrl+C returns `cli.ErrUserAborted`. In terminals with
bracketed paste, `Input` flattens pasted line breaks and `Text` keeps them.
Pasting into `Confirm` never answers the question. Press Enter to submit
a single line or Ctrl+D to finish multiline text.

```go
indices, values, err := cli.MultiSelect("Regions", []string{
    "Zürich\tSwitzerland", "東京\tJapan", "Lima\tPeru",
})
```

Type to filter by label or description. The picker ranks prefixes, then
substrings, then characters in order. Esc clears the filter. Move with the
arrow keys, Home, End, Page Up, and Page Down. In multi-select mode, Space
toggles a row and Tab toggles and advances. Enter returns the checked items
in input order, including items hidden by a filter. An empty selection is
valid. Indices refer to the original list. Values omit the tab and description.

Use `Picker[T]` to return application values directly. A label can appear
more than once, and the values can be slices or other non-comparable types.

```go
targets := cli.Picker[int]{
    Label: "Ports",
    Items: []cli.Choice[int]{
        {Label: "HTTP", Value: 80, Checked: true},
        {Label: "HTTPS", Value: 443, Keywords: "tls secure"},
        {Label: "Debug", Value: 6060, Disabled: true},
    },
}
ports, err := targets.MultiSelect() // []int
```

`targets.Select()` returns a single `int`. `MaxRows` caps the visible list
and defaults to eight rows.

### Terminal text

The [termtext package](termtext) measures display cells for help, tables,
and prompts. `termtext.Width` ignores ANSI escapes and `termtext.Truncate`
keeps grapheme clusters intact, closing active styles and links when clipping.
For plain text, `Next`, `Graphemes`, `Cut`, and `TrimLast` work at Unicode
grapheme boundaries. For example, Backspace deletes all of `👩🏽‍💻` in one step.

The segmentation tables come from Unicode 17.0. The [generator](termtext/gen.go)
uses local Unicode data files. Builds and tests use the checked-in tables
and boundary cases.

## Shell completion

Set `EnableShellCompletion: true` on the root command to add `completion`.
For example, build the demo on your path and load its script for the current
shell. In Zsh, initialize completion with `compinit` first.

```sh
source <(demo completion bash)  # Bash
source <(demo completion zsh)   # Zsh
```

Tab completes visible commands, aliases, and flags. The query uses the same
argument scanner as `Run` and skips flag setters, hooks, and actions.

## Using Go's flag package

Each invocation creates a fresh `*flag.FlagSet` for each command it visits.
Register standard flags alongside declarative flags with `cli.FlagFunc`.

```go
Flags: []cli.Flag{
    cli.BoolFlag{Name: "verbose", Aliases: []string{"v"}},
    cli.FlagFunc(func(fs *flag.FlagSet) {
        fs.Duration("timeout", 5*time.Second, "request timeout")
        fs.String("server", "localhost", "server address")
    }),
},
```

Read these with `cmd.Duration("timeout")`, `cmd.String("server")`, or
`cmd.FlagSet().Lookup("server")`. Use `Flags: cli.FromFlagSet(fs)` to reuse
an existing library's flags. In the other direction, call `opt.Apply(fs)`
to register a go-cli option on a standard flag set.

For a custom type `T` that implements `flag.Value` on `*T`, use
`cli.Option[T]` to get a fresh value each run. `opt.Lookup(cmd)` returns
the custom type even when its `flag.Getter` exposes another type. See the
[CSV flag example](cli_example_test.go) for quoted, comma-separated values.
`cmd.Value(name)` uses `flag.Getter` when available. `cmd.Generic(name)`
returns the underlying `flag.Value`.

## Migrating from the previous API

Commands and flags are now native go-cli types. Read parsed state on the
command passed to the callback. The original definition stays reusable.
Explicit `Destination` pointers, imported flag sets, and existing values
passed to `GenericFlag` still share caller-owned storage.

The former urfave typed positional declarations (`Argument`, `StringArg`,
`IntArgs`, and related aliases) are removed. Use `ValidateArgs` for argument
counts and parse values from `cmd.Args()` in the action. `Args` is a string
slice with `Get`, `First`, `Tail`, `Len`, `Present`, and `Slice` helpers.
