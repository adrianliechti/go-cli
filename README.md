# go-cli

Build command-line tools with nested commands, Go flags, and interactive prompts.
The only module dependencies are `golang.org/x/term` and `golang.org/x/sys`.

```go
package main

import (
    "context"
    "fmt"
    "os"

    "github.com/adrianliechti/go-cli"
)

func main() {
    app := cli.Command{
        Name: "cluster",
        Usage: "Manage containers",
        Suggest: true,
        Flags: []cli.Flag{
            cli.StringFlag{Name: "namespace", Value: "default", Usage: "target namespace"},
        },
        Commands: []*cli.Command{{
            Name: "run",
            Usage: "Start a container",
            ArgsUsage: "IMAGE",
            ValidateArgs: cli.ExactArgs(1),
            Flags: []cli.Flag{
                cli.StringSliceFlag{Name: "port", Aliases: []string{"p"}, Usage: "forward a port"},
            },
            Action: func(ctx context.Context, cmd *cli.Command) error {
                _, err := fmt.Fprintln(cmd.Writer, cmd.String("namespace"), cmd.Args().First(), cmd.StringSlice("port"))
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
`go run ./cmd/demo --light` to try it in a terminal.

## Commands and flags

- Pass the full argument vector to `Run`. If `Name` is empty, the executable
  supplies the name. `Run` returns errors to the caller. Help and version
  requests write to `Writer` and skip hooks and actions.
- Parent flags work before or after a subcommand. Use `Local: true` to keep a
  flag on its declaring command. A child can reuse a parent's shorthand.
- Flags can follow positional arguments. Exact names like `-port` take
  precedence over grouped short options like `-vvp8080`. Use `--keep=false`
  to turn off a boolean.
- Slice and map flags accept repeated occurrences and comma-separated values.
  The first occurrence replaces the default. Set `NoSplit: true` for literal
  commas. Map entries use `key=value`.
- `IsSet` distinguishes input from defaults. `Count` counts occurrences across
  all aliases. `Required` checks for explicit input, including `--flag=false`.
- `--` ends option parsing. The remaining words appear unchanged in `cmd.Args()`.
  `cmd.ArgsLenAtDash()` gives the split index, or -1 when no separator was used.
- Use `ValidateArgs` with `ExactArgs`, `MinimumArgs`, `MaximumArgs`, or your own
  check. `Before` runs from root to leaf and can pass a new context down.
  `After` runs in reverse order, including when the action fails.
- `--help`, `-h`, and `help <command>` use the command tree. A non-empty
  `Version` enables `--version` and `-v` where those names are available.

## Help

Use `Usage` for the short summary, `Description` for additional detail, and
`ArgsUsage` for positional arguments. For example, `ArgsUsage: "IMAGE"` gives
`cluster run [flags] IMAGE` in the example above. Use `UsageText` to replace
the generated usage lines.

Help lists commands and flags alphabetically within each section. Inherited
flags appear under **Global Flags**. Descriptions wrap to the terminal width
and move below the labels on narrow screens. Redirected output uses 80 columns.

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
`cli.Option[T]` to get a fresh value each run. `cmd.Value(name)` uses
`flag.Getter` when available. `cmd.Generic(name)` returns the underlying
`flag.Value`.

## Migrating from the previous API

Commands and flags are now native go-cli types. Read parsed state on the
command passed to the callback. The original definition stays reusable.
Explicit `Destination` pointers, imported flag sets, and existing values
passed to `GenericFlag` still share caller-owned storage.

The former urfave typed positional declarations (`Argument`, `StringArg`,
`IntArgs`, and related aliases) are removed. Use `ValidateArgs` for argument
counts and parse values from `cmd.Args()` in the action. `Args` is a string
slice with `Get`, `First`, `Tail`, `Len`, `Present`, and `Slice` helpers.
