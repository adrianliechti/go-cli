package cli

import (
	"flag"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/term"

	"github.com/adrianliechti/go-cli/termtext"
)

// ShowAppHelp prints help for the root of the current invocation.
func ShowAppHelp(cmd *Command) error { return ShowCommandHelp(cmd.Root()) }

// ShowCommandHelp prints help without running any command hooks or actions.
func ShowCommandHelp(cmd *Command) error {
	if cmd.set == nil {
		var err error
		cmd, err = cmd.prepare(nil)
		if err != nil {
			return err
		}
	}
	var flags, global helpRows
	for _, f := range cmd.flags {
		if f.hidden {
			continue
		}
		if f.owner == cmd {
			flags = append(flags, f.help(cmd))
		} else {
			global = append(global, f.help(cmd))
		}
	}

	commands := cmd.VisibleCommands()
	groups := make(map[string]helpRows)
	var categories []string
	for _, child := range commands {
		if _, ok := groups[child.Category]; !ok && child.Category != "" {
			categories = append(categories, child.Category)
		}
		groups[child.Category] = append(groups[child.Category], helpRow{
			name: child.Name, label: strings.Join(child.Names(), ", "), usage: child.Usage,
		})
	}
	if len(commands) > 0 && cmd.hasHelpCommand() {
		groups[""] = append(groups[""], helpRow{"help", "help", "show help for a command"})
	}

	var b strings.Builder
	cols := helpWidth(cmd.Writer)
	cmd.writeUsage(&b, cols, len(commands) > 0, len(flags)+len(global) > 0)
	groups[""].write(&b, "Available Commands", cols)
	for _, category := range categories {
		groups[category].write(&b, category, cols)
	}
	flags.write(&b, "Flags", cols)
	global.write(&b, "Global Flags", cols)
	if len(commands) > 0 && !cmd.HideHelp {
		b.WriteByte('\n')
		writeWrapped(&b, "Use \""+cmd.FullName()+" [command] --help\" for more information about a command.", 0, cols)
		b.WriteByte('\n')
	}
	_, err := io.WriteString(cmd.Writer, b.String())
	return err
}

func (c *Command) writeUsage(b *strings.Builder, cols int, hasCommands, hasFlags bool) {
	name := c.FullName()
	summary := c.Usage
	if !c.HideVersion && c.Version != "" {
		if strings.EqualFold(summary, name) {
			summary += " " + c.Version
		} else {
			if summary != "" {
				summary = " - " + summary
			}
			summary = name + " " + c.Version + summary
		}
	}
	for _, text := range []string{summary, c.Description} {
		if text != "" {
			writeWrapped(b, text, 0, cols)
			b.WriteString("\n\n")
		}
	}

	line := func(s string) {
		b.WriteString("  ")
		writeWrapped(b, s, 2, cols)
		b.WriteByte('\n')
	}
	switch {
	case strings.HasPrefix(c.UsageText, "Usage:"):
		writeWrapped(b, c.UsageText, 0, cols)
		b.WriteByte('\n')
	case c.UsageText != "":
		b.WriteString("Usage:\n")
		line(c.UsageText)
	default:
		b.WriteString("Usage:\n")
		if !c.group || !hasCommands {
			usage := name
			if hasFlags {
				usage += " [flags]"
			}
			if c.ArgsUsage != "" {
				usage += " " + c.ArgsUsage
			}
			line(usage)
		}
		if hasCommands {
			line(name + " [command]")
		}
	}
	if len(c.Aliases) > 0 {
		b.WriteString("\nAliases:\n")
		line(strings.Join(c.Names(), ", "))
	}
}

func (c *Command) helpTopic(names []string) error {
	for _, name := range names {
		child := c.Command(name)
		if child == nil {
			return c.unknownCommand(name)
		}
		var err error
		c, err = child.prepare(c)
		if err != nil {
			return err
		}
	}
	return ShowCommandHelp(c)
}

type helpRow struct {
	name, label, usage string
}

type helpRows []helpRow

func helpWidth(w io.Writer) int {
	if file, ok := w.(*os.File); ok {
		if width, _, err := term.GetSize(int(file.Fd())); err == nil && width > 0 {
			return width
		}
	}
	return 80
}

func (rows helpRows) write(b *strings.Builder, title string, cols int) {
	if len(rows) == 0 {
		return
	}
	slices.SortFunc(rows, func(a, b helpRow) int { return strings.Compare(a.name, b.name) })
	b.WriteString("\n" + strings.TrimSuffix(title, ":") + ":\n")
	width := 0
	for _, row := range rows {
		width = max(width, termtext.Width(row.label))
	}
	// Stack the descriptions when fewer than 24 columns would be available.
	stack := cols-(width+4) < 24
	for _, row := range rows {
		label := row.label
		if stack {
			label = strings.TrimLeft(label, " ")
		}
		b.WriteString("  " + label)
		if row.usage != "" {
			if stack {
				b.WriteString("\n      ")
				writeWrapped(b, row.usage, 6, cols)
			} else {
				b.WriteString(strings.Repeat(" ", width-termtext.Width(label)+2))
				writeWrapped(b, row.usage, width+4, cols)
			}
		}
		b.WriteByte('\n')
	}
}

// Continuation lines start under the description, including explicit breaks.
func writeWrapped(b *strings.Builder, text string, indent, cols int) {
	if !strings.Contains(text, "\n") && termtext.Width(text) <= cols-indent {
		b.WriteString(text)
		return
	}
	padding := strings.Repeat(" ", indent)
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			b.WriteByte('\n')
			if line != "" {
				b.WriteString(padding)
			}
		}
		if termtext.Width(line) <= cols-indent {
			b.WriteString(line)
			continue
		}
		pos := indent
		for word := range strings.FieldsSeq(line) {
			size := termtext.Width(word)
			if pos > indent {
				if pos+1+size > cols {
					b.WriteString("\n" + padding)
					pos = indent
				} else {
					b.WriteByte(' ')
					pos++
				}
			}
			// Some scripts do not separate words with spaces. Break long
			// plain text only between clusters. Preserve styled words intact.
			if size > cols-indent && cols-indent >= 2 && !strings.ContainsRune(word, '\x1b') {
				for size > cols-indent {
					head, rest, used := termtext.Cut(word, cols-indent)
					b.WriteString(head)
					b.WriteString("\n" + padding)
					word, size = rest, size-used
				}
			}
			b.WriteString(word)
			pos += size
		}
	}
}

func flagName(name string) string {
	if utf8.RuneCountInString(name) == 1 {
		return "-" + name
	}
	return "--" + name
}

func (f *boundFlag) names(c *Command) []string {
	names := []string{flagName(f.Name)}
	for _, alias := range f.aliases {
		if c.lookup(alias) == f {
			names = append(names, flagName(alias))
		}
	}
	return names
}

func (c *Command) flagNames() []string {
	var names []string
	for _, f := range c.flags {
		if !f.hidden {
			names = append(names, f.names(c)...)
		}
	}
	return names
}

func (f *boundFlag) help(c *Command) helpRow {
	names := f.names(c)
	// Keep the short option in its own column, leaving room for "-x, "
	// on flags with no shorthand. Only reorder the display names.
	short := slices.IndexFunc(names, func(s string) bool { return !strings.HasPrefix(s, "--") })
	if short < 0 {
		names[0] = "    " + names[0]
	} else if short > 0 {
		alias := names[short]
		copy(names[1:], names[:short])
		names[0] = alias
	}
	label := strings.Join(names, ", ")
	kind, usage := flag.UnquoteUsage(&f.Flag)
	if kind == "value" {
		switch f.Get().(type) {
		case []string:
			kind = "string..."
		case []int:
			kind = "int..."
		case []uint:
			kind = "uint..."
		case []float64:
			kind = "float..."
		case map[string]string:
			kind = "key=value..."
		case *time.Time:
			kind = "time"
		}
	}
	if kind != "" {
		label += " " + kind
	}
	if f.required {
		usage = strings.TrimSpace(usage + " (required)")
	} else if text := f.defaultUsage(); text != "" && !f.hideDefault {
		usage = strings.TrimSpace(usage + " (default: " + text + ")")
	}
	if f.envVar != "" {
		usage = strings.TrimSpace(usage + " (env: " + f.envVar + ")")
	}
	return helpRow{f.Name, label, usage}
}

func (f *boundFlag) defaultUsage() string {
	if f.defaultText != "" {
		return f.defaultText
	}
	if _, ok := f.Get().(string); ok && f.DefValue != "" {
		return strconv.Quote(f.DefValue)
	}
	switch f.DefValue {
	case "", "false", "0", "0s", "[]", "map[]", "0001-01-01T00:00:00Z":
		return ""
	}
	return f.DefValue
}
