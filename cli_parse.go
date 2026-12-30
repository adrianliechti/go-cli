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
		case word == "--" && c.defaultChild != nil:
			// Let the child handle the separator, including ArgsLenAtDash.
			line.next = words
			return line, nil
		case word == "--":
			line.dash = len(line.args)
			line.stopped = true
			words = words[1:]
		case len(word) > 1 && word[0] == '-':
			if line.flags == nil {
				// Allow one extra word for the separator before positionals.
				line.flags = make([]string, 0, len(words)+len(line.args)+1)
			}
			// A group of short flags must pass to the default as a whole,
			// even if the parent recognized the first few flags.
			before := line
			needsValue, unknown := c.scanFlag(&line, word)
			if unknown != "" {
				if c.defaultChild != nil {
					before.next = words
					return before, nil
				}
				return line, c.unknownFlag(unknown)
			}
			words = words[1:]
			if needsValue {
				if len(words) == 0 {
					return line, fmt.Errorf("%s: flag %s requires a value", c.FullName(), line.flags[len(line.flags)-1])
				}
				line.flags = append(line.flags, words[0])
				words = words[1:]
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

// A parent action handles unmatched positionals only without a default.
func (c *Command) isSubcommand(word string) bool {
	return c.group || c.defaultChild != nil || c.Command(word) != nil || word == "help" && c.hasHelpCommand()
}

// Only an explicit command consumes a word. An implicit child must see the
// original first argument, which can itself select one of its children.
func (c *Command) nextCommand(words []string) (*Command, []string) {
	if len(words) > 0 {
		if child := c.Command(words[0]); child != nil {
			return child, words[1:]
		}
	}
	return c.defaultChild, words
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
	case len(words) == 0 && (c.defaultChild == nil || line.stopped):
		return c, nil
	case len(words) > 0 && words[0] == "help" && c.hasHelpCommand():
		return nil, c.helpTopic(words[1:])
	}

	child, words := c.nextCommand(words)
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
	return next.parse(words)
}

// By default an exact Go flag name (-output or --output) takes precedence
// over a group of short options (-vofile). StrictFlagNames reserves a single
// dash for short options, even if the whole word matches a long name.
func (c *Command) scanFlag(line *commandLine, word string) (needsValue bool, unknown string) {
	body, long := strings.CutPrefix(word[1:], "-")
	name, _, attached := strings.Cut(body, "=")
	f := c.lookup(name)
	if c.StrictFlagNames && long && utf8.RuneCountInString(name) == 1 {
		return false, "--" + name
	}
	if !long && len(name) > 1 && (f == nil || c.StrictFlagNames) {
		for len(body) > 0 {
			_, n := utf8.DecodeRuneInString(body)
			short := body[:n]
			f = c.lookup(short)
			if f == nil {
				if c.StrictFlagNames {
					return false, "-" + short
				}
				return false, flagName(name)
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
		return false, flagName(name)
	}
	line.addFlag(f, word)
	// A bare help request ends a strict command even if invalid arguments
	// follow. A user-defined -h (for example, hostname) is an ordinary flag.
	if f.immediateHelp && !attached {
		line.stopped = true
	}
	return !attached && !f.IsBoolFlag(), ""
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
