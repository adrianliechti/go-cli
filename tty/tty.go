// Package tty manages the local terminal attached to a CLI.
package tty

import (
	"errors"
	"os"
	"sync"

	"golang.org/x/term"

	"github.com/adrianliechti/go-cli/internal/termfd"
)

// IsTerminal reports whether f is an open terminal.
func IsTerminal(f *os.File) bool {
	var ok bool
	termfd.Control(f, func(fd int) error {
		ok = term.IsTerminal(fd)
		return nil
	})
	return ok
}

// MakeRaw puts the terminal in raw mode. On Windows it also enables virtual
// terminal processing on out if it is a console. Pass nil as out to leave
// output untouched.
// Defer the returned restore function before reading input. It may be called
// more than once and always returns the result of the first call.
func MakeRaw(in, out *os.File) (restore func() error, err error) {
	var state *term.State
	err = termfd.Control(in, func(fd int) error {
		var err error
		state, err = term.MakeRaw(fd)
		return err
	})
	if err != nil {
		return nil, err
	}
	restoreInput := func() error {
		return termfd.Control(in, func(fd int) error {
			return term.Restore(fd, state)
		})
	}
	restoreOutput, err := setupOutput(out)
	if err != nil {
		return nil, errors.Join(err, restoreInput())
	}
	return sync.OnceValue(func() error {
		if restoreOutput != nil {
			return errors.Join(restoreOutput(), restoreInput())
		}
		return restoreInput()
	}), nil
}

// WithRaw runs fn in raw mode and restores the terminal when fn returns or
// panics. For redirected or nil input it calls fn with the streams unchanged.
// To handle cancellation, have fn return when its context is canceled.
func WithRaw(in, out *os.File, fn func() error) (err error) {
	if !IsTerminal(in) {
		return fn()
	}
	restore, err := MakeRaw(in, out)
	if err != nil {
		return err
	}
	defer func() {
		if e := restore(); e != nil {
			err = errors.Join(err, e)
		}
	}()
	return fn()
}
