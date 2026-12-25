package cli

import (
	"flag"
	"fmt"
	"io"
	"time"
)

// All spellings of an option, including inherited ones, use the same
// flag.Value. Keep the Go flag's original value for parsing and help.
type boundFlag struct {
	flag.Flag
	owner       *Command
	aliases     []string
	local       bool
	required    bool
	hidden      bool
	defaultText string
	hideDefault bool
	count       int
}

type describedFlag interface {
	describe(*flag.FlagSet) *boundFlag
}

func (o Option[T]) describe(fs *flag.FlagSet) *boundFlag {
	return &boundFlag{
		Flag:        *fs.Lookup(o.Name),
		aliases:     o.Aliases,
		local:       o.Local,
		required:    o.Required,
		hidden:      o.Hidden,
		defaultText: o.DefaultText,
		hideDefault: o.HideDefault,
	}
}

func (f *boundFlag) Set(s string) error {
	if err := f.Value.Set(s); err != nil {
		return err
	}
	f.count++
	return nil
}

func (f *boundFlag) String() string {
	if f.Value == nil {
		return ""
	}
	return f.Value.String()
}

func (f *boundFlag) IsBoolFlag() bool {
	v, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && v.IsBoolFlag()
}

func (f *boundFlag) Get() any {
	if v, ok := f.Value.(flag.Getter); ok {
		return v.Get()
	}
	return f.Value
}

func (c *Command) bindFlags() error {
	c.set = flag.NewFlagSet(c.Name, flag.ContinueOnError)
	// Return usage errors exactly once. Restore ordinary FlagSet output
	// for callers after parsing.
	c.set.SetOutput(io.Discard)
	c.set.Usage = func() {}
	c.flags = make([]*boundFlag, 0, len(c.Flags)+2)
	var native bool
	for _, def := range c.Flags {
		if def == nil {
			return fmt.Errorf("nil flag declaration")
		}
		if err := def.Apply(c.set); err != nil {
			return err
		}
		if opt, ok := def.(describedFlag); ok {
			c.track(opt.describe(c.set))
		} else {
			native = true
		}
	}
	if native {
		c.set.VisitAll(func(f *flag.Flag) {
			if v, ok := f.Value.(*boundFlag); !ok || v.owner != c {
				c.track(&boundFlag{Flag: *f})
			}
		})
	}

	// A command's own names take precedence over inherited ones, including
	// shorthands. Never reintroduce an alias shadowed further up the path.
	if c.parent != nil {
		for _, f := range c.parent.flags {
			if f.local || c.set.Lookup(f.Name) != nil {
				continue
			}
			c.inherit(f, f.Name)
			for _, alias := range f.aliases {
				if c.parent.lookup(alias) == f && c.set.Lookup(alias) == nil {
					c.inherit(f, alias)
				}
			}
			c.flags = append(c.flags, f)
		}
	}
	if !c.HideHelp {
		c.builtin("help", "h", "show help", &c.showHelp)
	}
	if !c.HideVersion && c.Version != "" {
		c.builtin("version", "v", "print the version", &c.showVersion)
	}
	return nil
}

func (c *Command) inherit(f *boundFlag, name string) {
	c.set.Var(f, name, f.Usage)
	c.set.Lookup(name).DefValue = f.DefValue
}

func (c *Command) track(f *boundFlag) {
	f.owner = c
	c.set.Lookup(f.Name).Value = f
	for _, alias := range f.aliases {
		c.set.Lookup(alias).Value = f
	}
	c.flags = append(c.flags, f)
}

func (c *Command) builtin(name, alias, usage string, dst *bool) {
	if c.set.Lookup(name) != nil {
		return
	}
	c.set.BoolVar(dst, name, false, usage)
	f := &boundFlag{Flag: *c.set.Lookup(name), local: true}
	if c.set.Lookup(alias) == nil {
		c.set.Var(f.Value, alias, usage)
		f.aliases = []string{alias}
	}
	c.track(f)
}

func (c *Command) lookup(name string) *boundFlag {
	if c.set != nil {
		if f := c.set.Lookup(name); f != nil {
			v, _ := f.Value.(*boundFlag)
			return v
		}
	}
	return nil
}

// Set uses the same conversion and occurrence tracking as command-line input.
func (c *Command) Set(name, value string) error {
	if c.set == nil {
		return fmt.Errorf("no active flag set")
	}
	return c.set.Set(name, value)
}

// Count counts occurrences across all aliases. Defaults do not count.
func (c *Command) Count(name string) int {
	if f := c.lookup(name); f != nil {
		return f.count
	}
	return 0
}

func (c *Command) IsSet(name string) bool { return c.Count(name) != 0 }

// Value returns the parsed Go value, or the flag.Value itself for a custom
// flag that doesn't implement flag.Getter.
func (c *Command) Value(name string) any {
	if f := c.lookup(name); f != nil {
		return f.Get()
	}
	return nil
}

func get[T any](c *Command, name string) T {
	v, _ := c.Value(name).(T)
	return v
}

func (c *Command) Bool(name string) bool                   { return get[bool](c, name) }
func (c *Command) String(name string) string               { return get[string](c, name) }
func (c *Command) Int(name string) int                     { return get[int](c, name) }
func (c *Command) Int64(name string) int64                 { return get[int64](c, name) }
func (c *Command) Uint(name string) uint                   { return get[uint](c, name) }
func (c *Command) Uint64(name string) uint64               { return get[uint64](c, name) }
func (c *Command) Float(name string) float64               { return get[float64](c, name) }
func (c *Command) Duration(name string) time.Duration      { return get[time.Duration](c, name) }
func (c *Command) StringSlice(name string) []string        { return get[[]string](c, name) }
func (c *Command) IntSlice(name string) []int              { return get[[]int](c, name) }
func (c *Command) UintSlice(name string) []uint            { return get[[]uint](c, name) }
func (c *Command) FloatSlice(name string) []float64        { return get[[]float64](c, name) }
func (c *Command) StringMap(name string) map[string]string { return get[map[string]string](c, name) }

func (c *Command) Timestamp(name string) time.Time {
	if v := get[*time.Time](c, name); v != nil {
		return *v
	}
	return time.Time{}
}

func (c *Command) Generic(name string) flag.Value {
	if f := c.lookup(name); f != nil {
		return f.Value
	}
	return nil
}
