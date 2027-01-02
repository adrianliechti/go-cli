# go-cli

Build command-line tools with nested commands, Go flags, interactive prompts,
and full-screen terminal interfaces. Requires Go 1.25 or later and uses `golang.org/x/term`, `golang.org/x/sys`,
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
- Set `DefaultCommand` to a direct child's name or alias to select it when
  no subcommand is given. For example, adding `DefaultCommand: "run"` to
  `cluster` above makes `cluster -p8080:80 alpine` work like
  `cluster run -p8080:80 alpine`. Unmatched arguments go to the default
  command even if the parent has an action. Explicit commands, `help`,
  `--help`, and `--version` still work as usual.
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

### Splitting and quoting shell words

Use [shlex](shlex) when a configuration file or prompt gives you one string.
Pass an existing argument vector such as `os.Args` straight to `Run`.

```go
// import "github.com/adrianliechti/go-cli/shlex"
args, err := shlex.Split(`store --file "My Keys" --label ''`, true)
if err != nil {
    return err
}
fmt.Printf("%q\n", args) // ["store" "--file" "My Keys" "--label" ""]
```

POSIX mode (`true`) removes quotes, joins adjacent fragments and handles
backslash escapes. With `false`, leading quotes group words and the result
keeps quotes and backslashes. Neither mode expands variables, interprets
operators, or runs commands. Discard the result on error because the last
word may be incomplete.

The same rules apply on every OS. For a Git helper on Windows, quote paths
such as `'C:\Program Files\Git\helper.exe'` or use forward slashes. An
unquoted backslash escapes the next character in POSIX mode. Pass scripts
for PowerShell or `cmd.exe` intact to the corresponding shell.

Use `shlex.Quote` for one literal word in a POSIX shell script. `shlex.Join`
quotes every argument, including empty strings and embedded single quotes.
Shell arguments cannot contain NUL. Pass unquoted arguments to `exec.Command`
when launching a program directly.

```go
script := "cd " + shlex.Quote("Alex's files") + " && pwd"
command := shlex.Join([]string{"printf", "%s", "$HOME"}) // prints literal $HOME
```

### Pseudo-terminals

Use [pty](pty) to run a program in a terminal of its own on Linux, macOS and
Windows (ConPTY). The terminal is all of the program's standard streams.

```go
// import "github.com/adrianliechti/go-cli/pty"
term, err := pty.StartTerminal(exec.Command("git", "log"), pty.Winsize{Rows: 24, Cols: 120})
if err != nil {
    return err
}
defer term.Close()
if _, err := io.Copy(os.Stdout, term); err != nil {
    return err
}
return term.Wait()
```

Write input to the terminal, with `"\r"` for Enter, and change its size with
`Resize`. `Foreground` returns the process that a shell runs right now, or 0.
`Close` hangs up, and kills the program if it does not end. `pty.Supported` is
false on other platforms.

Many versions of Windows drop images and other new sequences. A terminal
emulator can bring Microsoft's current `conpty.dll` along, with its
`OpenConsole.exe`, and call `pty.LoadConsole(path)` before it starts programs.

On Linux and macOS, a terminal is also a file. `pty.StartWithSize` returns it
and attaches it to each unset standard stream. The command keeps its context
and process attributes, and the caller calls `cmd.Wait`. `pty.Setsize` resizes
it, and `pty.InheritSize(os.Stdin, master)` copies the local dimensions. On
Linux, reading ends with `EIO` in place of `io.EOF`. These functions return
`pty.ErrUnsupported` on Windows.

### Local terminal

Use [tty](tty) to read the size of a terminal and handle raw keyboard input.
`tty.GetSize(os.Stdout, os.Stdin)` returns the first usable size and a boolean.
`tty.WatchSize` sends the initial size and changes until its context is canceled.
It listens for `SIGWINCH` on Unix and polls the console window on Windows.

```go
// import "github.com/adrianliechti/go-cli/tty"
return tty.WithRaw(os.Stdin, os.Stdout, func() error {
    ctx, cancel := context.WithCancel(ctx)
    defer cancel()
    sizes := tty.WatchSize(ctx, os.Stdout, os.Stdin)
    return stream(ctx, os.Stdin, os.Stdout, sizes)
})
```

`WithRaw` passes redirected input through unchanged. With a terminal it
restores the original settings when the callback exits, including on panic.
Have the callback return when its context is canceled. For a longer-lived
session call `restore, err := tty.MakeRaw(os.Stdin, os.Stdout)`, check the
error, and defer `restore()`. On Windows this also enables and restores
virtual terminal output when stdout is a console.

A read from a terminal waits until the user types something, and then takes input
that was meant for somebody else. `tty.NewReader(os.Stdin)` returns a reader with
a `Cancel` method, which ends such a read.

`tty.IsLight(os.Stdin, os.Stdout)` reports whether the background is light, for
a program to choose its colors. It asks the terminal and falls back to
`COLORFGBG`. Call it before anything else reads the input. On Windows, only the
variable counts.

### Clipboard

Use [clipboard](clipboard) to exchange text, files and images with other programs:

```go
// import "github.com/adrianliechti/go-cli/clipboard"
content, err := clipboard.Read() // content.Files, content.Text, content.Image
confirmed, err := clipboard.Write("text", os.Stdout)
```

It calls the Windows API, `osascript` and `pbcopy` on macOS, and `wl-copy`,
`xclip` or `xsel` elsewhere. In WSL it also reaches the clipboard of Windows.
Over SSH, inside tmux and without any of these tools `Write` asks the terminal
to copy, with OSC 52. Terminals do not answer, so `confirmed` is false if
nothing else did the job. `Read` returns `clipboard.ErrRemote` over SSH, where
only pasting in the terminal works.

Both can take seconds if another program does not answer. In a full-screen
program call them from a goroutine and pass the `tui.Terminal` to `Write`.

## Help

Use `Usage` for the short summary, `Description` for additional detail, and
`ArgsUsage` for positional arguments. For example, `ArgsUsage: "IMAGE"` gives
`cluster run [flags] IMAGE` in the example above. Use `UsageText` to replace
the generated usage lines. Begin it with `Usage:` to supply the heading on
the same line, for example `Usage: tool run [OPTIONS] IMAGE`.

Help lists commands and flags alphabetically within each section. Inherited
flags appear under **Global Flags**. Descriptions wrap to the terminal width
and move below the labels on narrow screens. Redirected output uses 80 columns.

## Messages and colors

`Info`, `Title`, `Done`, `Fields`, `Table` and `Run` print to standard output.
`Debug`, `Warn`, `Error` and `Failed` print to standard error. Each of the two
only gets colors and styles if it is a terminal, so `app | grep` and
`app 2> log` receive plain text. Without a terminal, `Run` prints the result
but no spinner. Set `NO_COLOR` to get plain messages in a terminal as well.
Output of the `markdown` and `highlight` packages depends on the theme that you
pass instead.

`RGB.Color` and `RGB.Bg` are meant for standard output and follow the same
rules.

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

Type to filter by label or description. The picker uses the fuzzy search
described below. Esc clears the filter. Move with the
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

### Editing lines

[readline](readline) is for a program with a prompt of its own, such as a shell.
The user edits the line with the keys of Bash: arrows, Ctrl+A, Ctrl+E, Ctrl+W,
Alt+B and so on. Up and Down go through the history, Ctrl+R searches it and Tab
completes.

```go
// import "github.com/adrianliechti/go-cli/readline"
editor := readline.Editor{Complete: func(line string, pos int) (int, []string) {
    start := strings.LastIndex(line[:pos], " ") + 1
    return start, namesWith(line[start:pos]) // each replaces line[start:pos]
}}
for {
    line, err := editor.Read(ctx, "> ")
    if errors.Is(err, readline.ErrInterrupt) {
        continue // Ctrl+C
    }
    if err != nil {
        return err // io.EOF after Ctrl+D
    }
    editor.History = append(editor.History, line)
    run(line)
}
```

A pasted text or an entry of the history can have several lines. Enter submits
all of them. `Read` restores the terminal before it returns and leaves input
after the line to the program that `run` starts. Redirected input is read line
by line.

### Fuzzy search

[fuzzy](fuzzy) returns original indices in ranked order. It prefers exact
matches, then prefixes, substrings, word initials and other characters in
order. Ties keep their input order. Matching ignores case and ANSI escapes
and treats canonically equivalent Unicode spellings alike.

```go
// import "github.com/adrianliechti/go-cli/fuzzy"
items := []string{"Magic", "Go CLI", "GC settings"}
matches := fuzzy.Find("gc", items) // [2 1 0]
```

For repeated queries, build an index once with `fuzzy.New(items)` and call
`index.Find(query)` on each keystroke. `fuzzy.NewFunc` lets you supply the
search text for each record, including keywords the UI doesn't display.

### Terminal text

The [termtext package](termtext) measures display cells for help, tables,
and prompts. `termtext.Width` ignores ANSI escapes and `termtext.Truncate`
keeps grapheme clusters intact, closing active styles and links when clipping.
`termtext.Wrap("hello 東京", 5)` returns `[]string{"hello", "東京"}`.
Wrapping preserves line breaks and reopens styles and supported HTTP,
HTTPS and file hyperlinks on continuation lines. Expand tabs before measuring.
For plain text, `Next`, `Graphemes`, `Cut`, and `TrimLast` work at Unicode
grapheme boundaries. For example, Backspace deletes all of `👩🏽‍💻` in one step.

`Slice`, `Highlight` and `Pad` cut, mark and fill columns of a styled line. Use
`Sanitize` for text from elsewhere: it removes escape sequences and invisible
characters that could change what the reader sees.

To copy what someone selects on the screen, wrap with `WrapMarked` and put
`TextStart` after decoration such as line numbers. `Unwrap` then returns the
text without either. The marks are invisible.

The [ansi package](ansi) builds the sequences themselves: `ansi.Fg` and
`ansi.Bg` for colors, constants such as `ansi.Bold`, and `ansi.Hyperlink`. Colors
fall back to the 256-color palette where the terminal needs it.

The segmentation tables come from Unicode 17.0. The [generator](termtext/gen.go)
uses local Unicode data files. Builds and tests use the checked-in tables
and boundary cases.

## Markdown and source code

`markdown.Render` turns CommonMark, tables, task lists and strikethrough into
lines for a terminal. Each line fits the width and carries its own styles, so
lines can be scrolled, cut and combined.

```go
lines := markdown.Render(source, markdown.Options{Width: 80, Theme: markdown.DefaultTheme})
fmt.Println(strings.Join(lines, "\n"))
```

For a document that grows, such as a streamed answer, keep a
`markdown.Renderer`. It renders only the blocks that changed since the last call.
`markdown.Parse` returns the tree. `Options.Link` decides which destinations
become hyperlinks, and `Options.Selectable` adds the marks for `termtext.Unwrap`.

GitHub's alerts and footnotes work too, as do simple HTML such as `<details>`,
`<kbd>` and `<sub>`, and LaTeX math in `$…$`, `$$…$$`, `\(…\)` and `\[…\]`. Math
becomes Unicode text on one line, such as `∑ₖ₌₁ⁿ k = n(n+1)/2`. Other HTML and
unknown LaTeX commands stay as they are. A code fence can name its file and
mark lines, as in `go title="main.go" {2,4-6}`.

`highlight.Render(code, "go", highlight.DefaultTheme)` colors source code and
`highlight.Tokenize` returns the tokens. About 45 languages are built in. The
package recognizes their words and literals in one pass and does not parse them,
so it is small and copes with excerpts. In return, it can't tell a type from a
variable where only the context decides.

A theme maps each role to an escape sequence. The default themes use the
terminal's own 16 colors and the zero value uses none.

## Full-screen interfaces

The [tui package](tui) takes over the screen, reports keys, mouse, paste, focus
and size, and draws lines. The program owns its state and its loop:

```go
terminal := tui.NewTerminal()
if err := terminal.Start(); err != nil {
    return err
}
defer terminal.Stop()

list := tui.List[string]{Items: files}
list.Find = fuzzy.NewFunc(files, func(name string) string { return name }).Find
for {
    width, height := terminal.Size()
    lines := []string{"Open: " + list.Query}
    for _, item := range list.Visible(height - 1) {
        line := termtext.Truncate(files[item], width, "…")
        if item == list.Current() {
            line = ansi.Reverse + line + ansi.Reset
        }
        lines = append(lines, line)
    }
    terminal.Render(lines, nil)

    switch ev := (<-terminal.Events()).(type) {
    case tui.ResizeEvent:
        terminal.Resized(ev.Width, ev.Height)
    case tui.KeyEvent:
        switch {
        case ev.Key == tui.KeyEsc:
            return nil
        case ev.Key == tui.KeyCtrl && ev.Rune == 'z':
            terminal.Suspend()
        default:
            list.HandleKey(ev)
        }
    }
}
```

`Render` writes only the lines that changed. `List` and `Scroll` keep track of
the cursor, the query and the visible rows, and leave the look to the program.
`Overlay` draws a panel on top of a frame, `Center` places it and `Box` gives it
a border. `NewVirtualTerminal` runs a program against other streams in tests.

Ctrl+Z arrives as a key. Call `Suspend` for it to do what it does elsewhere: the
program stops, and draws its screen again once the shell continues it.

Run `go run ./cmd/demo tui README.md` for a small reader that uses all of them.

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
