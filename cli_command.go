package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type ActionFunc func(context.Context, *Command) error
type BeforeFunc func(context.Context, *Command) (context.Context, error)

// Command describes an executable or a subcommand. Run gives callbacks a
// separate copy for each invocation. Explicit destinations, imported values
// and user-provided streams remain owned by the caller.
type Command struct {
	Name        string
	Aliases     []string
	Usage       string
	UsageText   string // override usage lines, including the heading if prefixed with "Usage:"
	ArgsUsage   string
	Description string
	Category    string
	Version     string

	Commands []*Command
	Flags    []Flag

	// DefaultCommand names a direct child (or alias) to select when no
	// subcommand matches. The child receives the remaining arguments.
	DefaultCommand string

	// Validation precedes all hooks. Before runs from root to leaf. After
	// runs in reverse order for commands whose setup succeeded.
	ValidateArgs func(Args) error
	Before       BeforeFunc
	Action       ActionFunc
	After        ActionFunc

	Hidden                bool
	HideHelp              bool
	HideHelpCommand       bool
	HideVersion           bool
	Suggest               bool
	EnableShellCompletion bool // add a completion command at the root
	SkipFlagParsing       bool // forward the entire argument list unchanged
	StopOnNthArg          *int // forward everything after this many positionals

	// StrictFlagNames requires --long and -x, allowing groups like -it.
	// A bare built-in help flag ends parsing. Subcommands inherit this mode.
	StrictFlagNames bool

	Reader    io.Reader
	Writer    io.Writer
	ErrWriter io.Writer
	Metadata  map[string]any

	parent       *Command
	defaultChild *Command
	set          *flag.FlagSet
	flags        []*boundFlag
	dash         int
	group        bool
	showHelp     bool
	showVersion  bool
}

// Run takes a complete argument vector, including the executable name.
// Help and version requests write to Writer and return nil. All errors are
// returned to the caller, who decides how to report them and when to exit.
func (c Command) Run(ctx context.Context, argv []string) error {
	if len(argv) > 0 {
		if c.Name == "" {
			c.Name = filepath.Base(argv[0])
		}
		argv = argv[1:]
	}
	return c.RunArgs(ctx, argv)
}

// RunArgs runs a command after the caller has consumed the executable or
// subcommand name. Set Name to the full invocation to use in help and errors.
func (c Command) RunArgs(ctx context.Context, args []string) (err error) {
	cmd, err := c.parseArgs(args, true)
	if err != nil || cmd == nil {
		return err
	}
	for _, node := range slices.Backward(cmd.Lineage()) {
		if node.Before != nil {
			ctx, err = node.Before(ctx, node)
			if err != nil {
				return err
			}
		}
		if node.After != nil {
			defer func(ctx context.Context) {
				if afterErr := node.After(ctx, node); afterErr != nil {
					err = errors.Join(err, afterErr)
				}
			}(ctx)
		}
	}
	return cmd.Action(ctx, cmd)
}

// Parse takes arguments without the executable name. It returns the selected
// command after checking required flags and ValidateArgs, without running
// Before, Action, or After. No Action is required. Successful help, version,
// and shell completion requests write to Writer and return [flag.ErrHelp].
func (c Command) Parse(args []string) (*Command, error) {
	cmd, err := c.parseArgs(args, false)
	if cmd == nil && err == nil {
		return nil, flag.ErrHelp
	}
	return cmd, err
}

func (c Command) parseArgs(args []string, helpIfNoAction bool) (*Command, error) {
	root, err := c.prepare(nil)
	if err != nil {
		return nil, err
	}
	cmd, err := root.parse(args)
	if err != nil || cmd == nil {
		return nil, err
	}
	if cmd.isCompletion() {
		return nil, root.completion(cmd)
	}
	if helpIfNoAction && cmd.Action == nil {
		return nil, ShowCommandHelp(cmd)
	}

	for _, f := range cmd.flags {
		if err := f.resolve(); err != nil {
			return nil, fmt.Errorf("%s: %w", cmd.FullName(), err)
		}
	}
	if cmd.ValidateArgs != nil {
		if err := cmd.ValidateArgs(cmd.Args()); err != nil {
			return nil, fmt.Errorf("%s: %w", cmd.FullName(), err)
		}
	}
	return cmd, nil
}

func (c Command) prepare(parent *Command) (*Command, error) {
	c.parent = parent
	c.dash = -1
	// Adding shell completion must not turn a standalone parser into a
	// command group that rejects ordinary positional arguments.
	c.group = c.Action == nil && len(c.Commands) > 0
	if parent == nil {
		if c.Name == "" {
			c.Name = filepath.Base(os.Args[0])
		}
		if c.EnableShellCompletion {
			c.Commands = append(slices.Clone(c.Commands), completionCommand())
		}
	} else {
		c.HideHelp = c.HideHelp || parent.HideHelp
		c.HideHelpCommand = c.HideHelpCommand || parent.HideHelpCommand
		c.Suggest = c.Suggest || parent.Suggest
		c.StrictFlagNames = c.StrictFlagNames || parent.StrictFlagNames
		if c.Reader == nil {
			c.Reader = parent.Reader
		}
		if c.Writer == nil {
			c.Writer = parent.Writer
		}
		if c.ErrWriter == nil {
			c.ErrWriter = parent.ErrWriter
		}
	}
	if c.Reader == nil {
		c.Reader = os.Stdin
	}
	if c.Writer == nil {
		c.Writer = os.Stdout
	}
	if c.ErrWriter == nil {
		c.ErrWriter = os.Stderr
	}
	seen := make(map[string]*Command, len(c.Commands))
	for _, child := range c.Commands {
		if child == nil {
			return nil, fmt.Errorf("%s: nil subcommand", c.FullName())
		}
		for _, name := range child.Names() {
			if name == "" || strings.HasPrefix(name, "-") || strings.ContainsAny(name, " \t\r\n") {
				return nil, fmt.Errorf("%s: invalid command name %q", c.FullName(), name)
			}
			if seen[name] != nil {
				return nil, fmt.Errorf("%s: duplicate command %q", c.FullName(), name)
			}
			seen[name] = child
		}
	}
	c.defaultChild = seen[c.DefaultCommand]
	if c.DefaultCommand != "" {
		if c.defaultChild == nil {
			return nil, fmt.Errorf("%s: unknown default command %q", c.FullName(), c.DefaultCommand)
		}
		// Defaults can descend without consuming input. Compare the original
		// definitions, since each command on the current path is a copy.
		for p := &c; p.parent != nil; p = p.parent {
			if p.parent.Command(p.Name) == c.defaultChild {
				return nil, fmt.Errorf("%s: cyclic default command %q", c.FullName(), c.DefaultCommand)
			}
		}
	}
	if err := c.bindFlags(); err != nil {
		return nil, fmt.Errorf("%s: %w", c.FullName(), err)
	}
	return &c, nil
}

// FlagSet exposes the standard flag set of the current invocation.
func (c *Command) FlagSet() *flag.FlagSet { return c.set }

func (c *Command) Names() []string { return append([]string{c.Name}, c.Aliases...) }

func (c *Command) HasName(name string) bool {
	return c.Name == name || slices.Contains(c.Aliases, name)
}

// Command looks up a direct subcommand by name or alias.
func (c *Command) Command(name string) *Command {
	for _, child := range c.Commands {
		if child.HasName(name) {
			return child
		}
	}
	return nil
}

func (c *Command) Root() *Command {
	for c.parent != nil {
		c = c.parent
	}
	return c
}

// Lineage returns the current command followed by each of its parents.
func (c *Command) Lineage() []*Command {
	var path []*Command
	for ; c != nil; c = c.parent {
		path = append(path, c)
	}
	return path
}

func (c *Command) FullName() string {
	if c.parent == nil {
		return c.Name
	}
	return c.parent.FullName() + " " + c.Name
}

func (c *Command) VisibleCommands() []*Command {
	var result []*Command
	for _, child := range c.Commands {
		if !child.Hidden {
			result = append(result, child)
		}
	}
	return result
}

func (c *Command) hasHelpCommand() bool {
	return len(c.Commands) > 0 && !c.HideHelp && !c.HideHelpCommand && c.Command("help") == nil
}

func (c *Command) commandNames() []string {
	var names []string
	for _, child := range c.VisibleCommands() {
		names = append(names, child.Names()...)
	}
	if c.hasHelpCommand() {
		names = append(names, "help")
	}
	return names
}

func (c *Command) unknownCommand(name string) error {
	var choices []string
	if c.Suggest {
		choices = c.commandNames()
	}
	return fmt.Errorf("%s: unknown command %q%s", c.FullName(), name, suggestion(name, choices))
}
