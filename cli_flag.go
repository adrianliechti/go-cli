package cli

import (
	"flag"
	"fmt"
	"iter"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Flag registers one or more options on a standard Go flag set.
type Flag interface {
	Apply(*flag.FlagSet) error
}

// FlagFunc adapts a function that declares standard library flags. It is
// called once per invocation, so it can allocate fresh values each time.
type FlagFunc func(*flag.FlagSet)

func (f FlagFunc) Apply(fs *flag.FlagSet) error {
	f(fs)
	return nil
}

// FromFlagSet imports the definitions of an existing Go flag set. The sets
// share the original values, including any variables bound with the Var methods.
func FromFlagSet(fs *flag.FlagSet) []Flag {
	var flags []Flag
	fs.VisitAll(func(f *flag.Flag) {
		flags = append(flags, importedFlag(*f))
	})
	return flags
}

type importedFlag flag.Flag

func (f importedFlag) Apply(fs *flag.FlagSet) error {
	if fs.Lookup(f.Name) != nil {
		return fmt.Errorf("duplicate flag %q", f.Name)
	}
	fs.Var(f.Value, f.Name, f.Usage)
	// Var uses the current value as the default. It may already contain
	// user input from a previous invocation.
	fs.Lookup(f.Name).DefValue = f.DefValue
	return nil
}

// Option is the common declaration behind StringFlag, BoolFlag, etc.
// Flags are inherited unless Local or ActionOnly is set. A flag's aliases
// share its value, so any spelling satisfies Required. For custom types T,
// implement flag.Value on *T, or use GenericFlag for an existing value.
type Option[T any] struct {
	Name        string
	Aliases     []string
	Usage       string
	Value       T
	Destination *T
	Required    bool
	Local       bool
	// ActionOnly is local and rejects use before a subcommand. Ordinary
	// local flags can still be used by the parent command's hooks.
	ActionOnly bool
	// EnvVar supplies a fallback for this command option. An explicit flag
	// wins, even if empty. Help prints only the name of the variable.
	EnvVar      string
	Hidden      bool
	DefaultText string
	HideDefault bool
	NoSplit     bool // keep each occurrence of a slice or map flag intact
	StopParsing bool // forward all words after this flag and its value unchanged
}

type (
	BoolFlag        = Option[bool]
	StringFlag      = Option[string]
	IntFlag         = Option[int]
	Int64Flag       = Option[int64]
	UintFlag        = Option[uint]
	Uint64Flag      = Option[uint64]
	FloatFlag       = Option[float64]
	DurationFlag    = Option[time.Duration]
	TimestampFlag   = Option[time.Time]
	StringSliceFlag = Option[[]string]
	IntSliceFlag    = Option[[]int]
	UintSliceFlag   = Option[[]uint]
	FloatSliceFlag  = Option[[]float64]
	StringMapFlag   = Option[map[string]string]
	GenericFlag     = Option[flag.Value]
)

func (o Option[T]) Names() []string {
	return append([]string{o.Name}, o.Aliases...)
}

// Apply registers the option and its aliases on a standard Go flag set.
// Command-specific behavior like Required and EnvVar is handled by Parse and Run.
func (o Option[T]) Apply(fs *flag.FlagSet) error {
	names := o.Names()
	for i, name := range names {
		if name == "" || strings.HasPrefix(name, "-") || strings.ContainsAny(name, "= \t\r\n") {
			return fmt.Errorf("invalid flag name %q", name)
		}
		if fs.Lookup(name) != nil || slices.Contains(names[:i], name) {
			return fmt.Errorf("duplicate flag %q", name)
		}
	}

	dst := o.Destination
	if dst == nil {
		dst = new(T)
	}
	*dst = o.Value
	if err := registerValue(fs, o.Name, o.Usage, dst, o.NoSplit); err != nil {
		return err
	}
	for _, alias := range o.Aliases {
		fs.Var(fs.Lookup(o.Name).Value, alias, o.Usage)
	}
	// A caller-owned flag.Value can still contain a secret read during a
	// previous invocation. Do not snapshot it into any spelling's help.
	if _, shared := any(o.Value).(flag.Value); shared && o.EnvVar != "" {
		for _, name := range names {
			fs.Lookup(name).DefValue = ""
		}
	}
	return nil
}

func registerValue(fs *flag.FlagSet, name, usage string, dst any, noSplit bool) error {
	switch p := dst.(type) {
	case *bool:
		fs.BoolVar(p, name, *p, usage)
	case *string:
		fs.StringVar(p, name, *p, usage)
	case *int:
		fs.IntVar(p, name, *p, usage)
	case *int64:
		fs.Int64Var(p, name, *p, usage)
	case *uint:
		fs.UintVar(p, name, *p, usage)
	case *uint64:
		fs.Uint64Var(p, name, *p, usage)
	case *float64:
		fs.Float64Var(p, name, *p, usage)
	case *time.Duration:
		fs.DurationVar(p, name, *p, usage)
	case *time.Time:
		fs.TextVar(p, name, *p, usage)
	case *[]string:
		fs.Var(newSlice(p, noSplit, func(s string) (string, error) { return s, nil }), name, usage)
	case *[]int:
		fs.Var(newSlice(p, noSplit, func(s string) (int, error) {
			v, err := strconv.ParseInt(s, 0, strconv.IntSize)
			return int(v), err
		}), name, usage)
	case *[]uint:
		fs.Var(newSlice(p, noSplit, func(s string) (uint, error) {
			v, err := strconv.ParseUint(s, 0, strconv.IntSize)
			return uint(v), err
		}), name, usage)
	case *[]float64:
		fs.Var(newSlice(p, noSplit, func(s string) (float64, error) {
			return strconv.ParseFloat(s, 64)
		}), name, usage)
	case *map[string]string:
		*p = maps.Clone(*p)
		fs.Var(&mapValue{dst: p, noSplit: noSplit}, name, usage)
	case *flag.Value:
		if *p == nil {
			return fmt.Errorf("flag %q needs a value", name)
		}
		fs.Var(*p, name, usage)
	case flag.Value:
		fs.Var(p, name, usage)
	default:
		return fmt.Errorf("unsupported destination %T for flag %q", dst, name)
	}
	return nil
}

// Each pass starts a fresh iterator so map flags can validate all entries
// before updating the destination.
func flagParts(s string, noSplit bool) iter.Seq[string] {
	return func(yield func(string) bool) {
		if noSplit {
			yield(s)
			return
		}
		strings.SplitSeq(s, ",")(yield)
	}
}

type sliceValue[T any] struct {
	dst     *[]T
	parse   func(string) (T, error)
	noSplit bool
	set     bool
}

func newSlice[T any](dst *[]T, noSplit bool, parse func(string) (T, error)) *sliceValue[T] {
	*dst = slices.Clone(*dst)
	return &sliceValue[T]{dst: dst, noSplit: noSplit, parse: parse}
}

func (v *sliceValue[T]) resetOccurrences() { v.set = false }
func (v *sliceValue[T]) Get() any          { return *v.dst }
func (v *sliceValue[T]) String() string {
	if v.dst == nil || len(*v.dst) == 0 {
		return ""
	}
	return fmt.Sprint(*v.dst)
}

func (v *sliceValue[T]) Set(s string) error {
	var values []T
	if v.set {
		values = *v.dst
	}
	for part := range flagParts(s, v.noSplit) {
		item, err := v.parse(part)
		if err != nil {
			return err
		}
		values = append(values, item)
	}
	*v.dst, v.set = values, true
	return nil
}

type mapValue struct {
	dst     *map[string]string
	noSplit bool
	set     bool
}

func (v *mapValue) resetOccurrences() { v.set = false }
func (v *mapValue) Get() any          { return *v.dst }
func (v *mapValue) String() string {
	if v.dst == nil || len(*v.dst) == 0 {
		return ""
	}
	return fmt.Sprint(*v.dst)
}

func (v *mapValue) Set(s string) error {
	parts := flagParts(s, v.noSplit)
	for part := range parts {
		if key, _, ok := strings.Cut(part, "="); !ok || key == "" {
			return fmt.Errorf("expected key=value, got %q", part)
		}
	}
	if !v.set {
		*v.dst = make(map[string]string)
		v.set = true
	}
	for part := range parts {
		key, value, _ := strings.Cut(part, "=")
		(*v.dst)[key] = value
	}
	return nil
}
