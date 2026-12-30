package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/adrianliechti/go-cli/shlex"
)

func completionCommand() *Command {
	return &Command{
		Name:      "completion",
		Usage:     "print a shell completion script",
		ArgsUsage: "bash|zsh",
		Flags:     []Flag{BoolFlag{Name: "query", Hidden: true}},
	}
}

func (c *Command) isCompletion() bool {
	return c.Name == "completion" && c.parent != nil && c.parent.parent == nil && c.parent.EnableShellCompletion
}

// The scripts pass the words as separate arguments after --. Nothing from
// the command line is evaluated as shell code or executed as a CLI action.
func (c *Command) completion(cmd *Command) error {
	if cmd.Bool("query") {
		return c.complete(cmd.Args(), cmd.Writer)
	}
	if cmd.NArg() == 0 {
		return ShowCommandHelp(cmd)
	}
	var script string
	switch cmd.Args().First() {
	case "bash":
		script = bashCompletion
	case "zsh":
		script = zshCompletion
	}
	if script == "" || cmd.NArg() != 1 {
		return fmt.Errorf("%s: expected bash or zsh", cmd.FullName())
	}
	// Quote the executable name as data and use only identifier-safe bytes
	// in the shell function name.
	name := shlex.Quote(c.Name)
	fn := fmt.Sprintf("_go_cli_%x", c.Name)
	_, err := io.WriteString(cmd.Writer, strings.NewReplacer("@fn@", fn, "@name@", name).Replace(script))
	return err
}

func (c *Command) complete(words []string, w io.Writer) error {
	prefix := ""
	if len(words) > 0 {
		prefix, words = words[len(words)-1], words[:len(words)-1]
	}
	for {
		line, err := c.scan(words)
		if err != nil || line.stopped {
			return nil
		}
		if len(line.next) == 0 {
			if (len(line.args) > 0 || line.actionOnly != nil) && !strings.HasPrefix(prefix, "-") {
				return nil
			}
			break
		}
		if line.next[0] == "help" && c.hasHelpCommand() {
			words = line.next[1:]
			continue
		}
		if line.actionOnly != nil {
			return nil
		}
		child, rest := c.nextCommand(line.next)
		if child == nil {
			return nil
		}
		words = rest
		c, err = child.prepare(c)
		if err != nil {
			return err
		}
	}

	var choices []string
	switch {
	case strings.HasPrefix(prefix, "-"):
		choices = c.flagNames()
		// Until a command is selected, flags of the visible default are
		// valid too. Inherited flags and built-ins should appear only once.
		for c.defaultChild != nil && !c.defaultChild.Hidden && !c.defaultChild.passthrough(0) {
			child, err := c.defaultChild.prepare(c)
			if err != nil {
				return err
			}
			for _, name := range child.flagNames() {
				if !slices.Contains(choices, name) {
					choices = append(choices, name)
				}
			}
			c = child
		}
	case c.isCompletion():
		choices = []string{"bash", "zsh"}
	default:
		choices = c.commandNames()
	}
	for _, choice := range choices {
		if strings.HasPrefix(choice, prefix) {
			if _, err := fmt.Fprintln(w, choice); err != nil {
				return err
			}
		}
	}
	return nil
}

const bashCompletion = `@fn@() {
    local candidate
    COMPREPLY=()
    while IFS= read -r candidate; do
        COMPREPLY+=("$candidate")
    done < <(command "${COMP_WORDS[0]}" completion --query -- "${COMP_WORDS[@]:1:COMP_CWORD}" 2>/dev/null)
}
complete -o default -F @fn@ -- @name@
`

const zshCompletion = `@fn@() {
    local -a candidates
    candidates=("${(@f)$(command "${words[1]}" completion --query -- "${(@)words[2,CURRENT-1]}" "$PREFIX" 2>/dev/null)}")
    if [[ -n $candidates[1] ]]; then
        compadd -- "${candidates[@]}"
    else
        _files
    fi
}
compdef @fn@ @name@
`
