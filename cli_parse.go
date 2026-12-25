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
}

func (c *Command) passthrough(n int) bool {
	return c.SkipFlagParsing || c.StopOnNthArg != nil && n >= *c.StopOnNthArg
}

// scan separates the flags and positional arguments belonging to this
// command from the next subcommand. Completion uses the same scan without
// applying any values (a flag.Func may have side effects).
func (c *Command) scan(words []string) (commandLine, error) {
	line := commandLine{dash: -1}
	for len(words) > 0 {
		word := words[0]
		switch {
		case c.parent == nil && c.EnableShellCompletion && len(line.args) == 0 && word == "completion":
			// A shell query must never reach a passthrough action.
			line.next = words
			return line, nil
		case c.passthrough(len(line.args)):
			line.args = append(line.args, words...)
			return line, nil
		case word == "--":
			line.dash = len(line.args)
			line.args = append(line.args, words[1:]...)
			return line, nil
		case len(word) > 1 && word[0] == '-':
			if line.flags == nil {
				// Allow one extra word for the separator before positionals.
				line.flags = make([]string, 0, len(words)+len(line.args)+1)
			}
			var err error
			line.flags, words, err = c.takeFlag(line.flags, words)
			if err != nil {
				return line, err
			}
		case len(line.args) == 0 && c.isSubcommand(word):
			line.next = words
			return line, nil
		default:
			line.args = append(line.args, word)
			words = words[1:]
		}
	}
	return line, nil
}

// A command can have both an action and children. A matching first
// positional selects a child. Otherwise it belongs to the action.
func (c *Command) isSubcommand(word string) bool {
	return len(c.Commands) > 0 && (c.Action == nil || c.Command(word) != nil || word == "help" && c.hasHelpCommand())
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
	next, err := child.prepare(c)
	if err != nil {
		return nil, err
	}
	return next.parse(words[1:])
}

// Prefer an exact Go flag name (-output or --output) over interpreting
// a single dash as a group of short options (-vofile).
func (c *Command) takeFlag(input, words []string) ([]string, []string, error) {
	word, rest := words[0], words[1:]
	body, long := strings.CutPrefix(word[1:], "-")
	name, _, attached := strings.Cut(body, "=")
	f := c.lookup(name)
	if f == nil && !long && len(name) > 1 {
		for len(body) > 0 {
			_, n := utf8.DecodeRuneInString(body)
			short := body[:n]
			f = c.lookup(short)
			if f == nil {
				return nil, nil, c.unknownFlag(name)
			}
			body = body[n:]
			word = "-" + short
			if len(body) == 0 {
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
			input = append(input, word)
		}
	}
	if f == nil {
		return nil, nil, c.unknownFlag(name)
	}
	input = append(input, word)
	if !attached && !f.IsBoolFlag() {
		if len(rest) == 0 {
			return nil, nil, fmt.Errorf("%s: flag %s requires a value", c.FullName(), word)
		}
		input = append(input, rest[0])
		rest = rest[1:]
	}
	return input, rest, nil
}

func (c *Command) unknownFlag(name string) error {
	var choices []string
	if c.Suggest {
		choices = c.flagNames()
	}
	name = flagName(name)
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
	for i := 0; i < len(a); i++ {
		diag := row[0]
		row[0]++
		for j := 0; j < len(b); j++ {
			cost := 0
			if a[i] != b[j] {
				cost = 1
			}
			diag, row[j+1] = row[j+1], min(row[j]+1, row[j+1]+1, diag+cost)
		}
	}
	return row[len(b)]
}
