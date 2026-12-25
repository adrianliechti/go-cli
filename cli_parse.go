package cli

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

type commandLine struct {
	flags, args []string
	next        []string
	dash        int
	stopped     bool
	actionOnly  *boundFlag
}

func (line *commandLine) addFlag(f *boundFlag, word string) {
	line.flags = append(line.flags, word)
	line.stopped = line.stopped || f.stopParsing
	if f.actionOnly && line.actionOnly == nil {
		line.actionOnly = f
	}
}

func (c *Command) passthrough(n int) bool {
	return c.SkipFlagParsing || c.StopOnNthArg != nil && n >= *c.StopOnNthArg
}

// scan separates the flags and positional arguments belonging to this
// command from the next subcommand. Completion uses the same scan without
// applying any values (a flag.Func may have side effects).
func (c *Command) scan(words []string) (commandLine, error) {
	line := commandLine{dash: -1}
	// A shell query must never reach a passthrough action. Once parsing has
	// stopped, even a word spelled "completion" belongs to the guest.
	if c.parent == nil && c.EnableShellCompletion && len(words) > 0 && words[0] == "completion" {
		line.next = words
		return line, nil
	}
	line.stopped = c.passthrough(0)
	for len(words) > 0 && !line.stopped {
		word := words[0]
		switch {
		case word == "--":
			line.dash = len(line.args)
			line.stopped = true
			words = words[1:]
		case len(word) > 1 && word[0] == '-':
			if line.flags == nil {
				// Allow one extra word for the separator before positionals.
				line.flags = make([]string, 0, len(words)+len(line.args)+1)
			}
			var err error
			words, err = c.takeFlag(&line, words)
			if err != nil {
				return line, err
			}
		case len(line.args) == 0 && c.isSubcommand(word):
			line.next = words
			return line, nil
		default:
			line.args = append(line.args, word)
			words = words[1:]
			line.stopped = c.passthrough(len(line.args))
		}
	}
	line.args = append(line.args, words...)
	return line, nil
}

// A command can have both an action and children. A matching first
// positional selects a child. Otherwise it belongs to the action.
func (c *Command) isSubcommand(word string) bool {
	return c.group || c.Command(word) != nil || word == "help" && c.hasHelpCommand()
}

// FlagSet.Parse stops at the first positional argument. Keep flags in
// input order, then supply the positional arguments after --.
func (c *Command) parse(words []string) (*Command, error) {
	line, err := c.scan(words)
	if err != nil {
		return nil, err
	}
	c.dash = line.dash
	input := line.flags
	words = line.next
	if len(line.args) > 0 {
		input = append(input, "--")
		input = append(input, line.args...)
	}
	if err := c.set.Parse(input); err != nil {
		return nil, fmt.Errorf("%s: %w", c.FullName(), err)
	}
	c.set.SetOutput(c.ErrWriter)
	c.set.Usage = func() { _ = ShowCommandHelp(c) }
	switch {
	case c.showHelp:
		return nil, ShowCommandHelp(c)
	case c.showVersion:
		_, err := fmt.Fprintln(c.Writer, c.FullName(), c.Version)
		return nil, err
	case len(words) == 0:
		return c, nil
	case words[0] == "help" && c.hasHelpCommand():
		return nil, c.helpTopic(words[1:])
	}

	child := c.Command(words[0])
	if child == nil {
		return nil, c.unknownCommand(words[0])
	}
	if f := line.actionOnly; f != nil {
		return nil, fmt.Errorf("%s: flag %s cannot be used with subcommand %q", c.FullName(), flagName(f.Name), child.Name)
	}
	next, err := child.prepare(c)
	if err != nil {
		return nil, err
	}
	return next.parse(words[1:])
}

// By default an exact Go flag name (-output or --output) takes precedence
// over a group of short options (-vofile). StrictFlagNames reserves a single
// dash for short options, even if the whole word matches a long name.
func (c *Command) takeFlag(line *commandLine, words []string) ([]string, error) {
	word, rest := words[0], words[1:]
	body, long := strings.CutPrefix(word[1:], "-")
	name, _, attached := strings.Cut(body, "=")
	f := c.lookup(name)
	if c.StrictFlagNames && long && utf8.RuneCountInString(name) == 1 {
		return nil, c.unknownFlag("--" + name)
	}
	if !long && len(name) > 1 && (f == nil || c.StrictFlagNames) {
		for len(body) > 0 {
			_, n := utf8.DecodeRuneInString(body)
			short := body[:n]
			f = c.lookup(short)
			if f == nil {
				if c.StrictFlagNames {
					return nil, c.unknownFlag("-" + short)
				}
				return nil, c.unknownFlag(flagName(name))
			}
			body = body[n:]
			word = "-" + short
			if len(body) == 0 || f.immediateHelp && body[0] != '=' {
				attached = false
				break
			}
			if body[0] == '=' {
				word += body
				attached = true
				break
			}
			if !f.IsBoolFlag() {
				word += "=" + body
				attached = true
				break
			}
			line.addFlag(f, word)
		}
	}
	if f == nil {
		return nil, c.unknownFlag(flagName(name))
	}
	line.addFlag(f, word)
	// A bare help request ends a strict command even if invalid arguments
	// follow. A user-defined -h (for example, hostname) is an ordinary flag.
	if f.immediateHelp && !attached {
		line.stopped = true
	}
	if !attached && !f.IsBoolFlag() {
		if len(rest) == 0 {
			return nil, fmt.Errorf("%s: flag %s requires a value", c.FullName(), word)
		}
		line.flags = append(line.flags, rest[0])
		rest = rest[1:]
	}
	return rest, nil
}

func (c *Command) unknownFlag(name string) error {
	var choices []string
	if c.Suggest {
		choices = c.flagNames()
	}
	return fmt.Errorf("%s: unknown flag %q%s", c.FullName(), name, suggestion(name, choices))
}

func suggestion(name string, choices []string) string {
	best, score := "", 3
	for _, choice := range choices {
		if d := distance(name, choice); d < score {
			best, score = choice, d
		}
	}
	if best == "" {
		return ""
	}
	return fmt.Sprintf(". Did you mean %q?", best)
}

// Levenshtein distance with one row of storage. Suggestions only use
// distances up to two, so skip candidates of very different lengths.
func distance(a, b string) int {
	if len(a) > len(b)+2 || len(b) > len(a)+2 {
		return 3
	}
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		diag := row[0]
		row[0]++
		for j := range len(b) {
			cost := 0
			if a[i] != b[j] {
				cost = 1
			}
			diag, row[j+1] = row[j+1], min(row[j]+1, row[j+1]+1, diag+cost)
		}
	}
	return row[len(b)]
}
