package cli

import (
	"fmt"
	"slices"
)

// Args holds the positional arguments of a command.
type Args []string

func (c *Command) Args() Args {
	if c.set == nil {
		return nil
	}
	return c.set.Args()
}

func (c *Command) NArg() int { return len(c.Args()) }

// ArgsLenAtDash reports how many positional arguments preceded --, or -1
// when no terminator was given.
func (c *Command) ArgsLenAtDash() int {
	if c.set == nil {
		return -1
	}
	return c.dash
}

func (a Args) Len() int        { return len(a) }
func (a Args) Present() bool   { return len(a) > 0 }
func (a Args) First() string   { return a.Get(0) }
func (a Args) Slice() []string { return slices.Clone(a) }
func (a Args) Tail() []string  { return a[min(1, len(a)):].Slice() }

// Get returns an empty string for an index outside the argument list.
func (a Args) Get(i int) string {
	if i < 0 || i >= len(a) {
		return ""
	}
	return a[i]
}

// ExactArgs requires exactly n positional arguments.
func ExactArgs(n int) func(Args) error {
	return func(args Args) error {
		if len(args) != n {
			return fmt.Errorf("expected %s, got %d", argumentCount(n), len(args))
		}
		return nil
	}
}

// MinimumArgs requires at least n positional arguments.
func MinimumArgs(n int) func(Args) error {
	return func(args Args) error {
		if len(args) < n {
			return fmt.Errorf("expected at least %s, got %d", argumentCount(n), len(args))
		}
		return nil
	}
}

// MaximumArgs accepts up to n positional arguments.
func MaximumArgs(n int) func(Args) error {
	if n == 0 {
		return ExactArgs(0)
	}
	return func(args Args) error {
		if len(args) > n {
			return fmt.Errorf("expected at most %s, got %d", argumentCount(n), len(args))
		}
		return nil
	}
}

func argumentCount(n int) string {
	switch n {
	case 0:
		return "no arguments"
	case 1:
		return "1 argument"
	}
	return fmt.Sprintf("%d arguments", n)
}
