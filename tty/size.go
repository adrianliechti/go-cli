package tty

import (
	"context"
	"os"
	"slices"

	"golang.org/x/term"

	"github.com/adrianliechti/go-cli/internal/termfd"
)

// Size gives the visible terminal dimensions in cells.
type Size struct {
	Width, Height int
}

// GetSize returns the first positive terminal size. Pass stdout followed by
// stdin for a fallback when output is redirected. Windows needs an output
// handle to read the console window.
func GetSize(files ...*os.File) (Size, bool) {
	for _, file := range files {
		var size Size
		err := termfd.Control(file, func(fd int) error {
			var err error
			size.Width, size.Height, err = term.GetSize(fd)
			return err
		})
		if err == nil && size.Width > 0 && size.Height > 0 {
			return size, true
		}
	}
	return Size{}, false
}

// WatchSize sends the initial size and subsequent changes, using the same
// file order as GetSize. It closes the channel when ctx is canceled or no
// terminal is available. Cancel ctx when done reading.
func WatchSize(ctx context.Context, files ...*os.File) <-chan Size {
	sizes := make(chan Size, 1)
	if ctx.Err() != nil || !slices.ContainsFunc(files, IsTerminal) {
		close(sizes)
		return sizes
	}
	files = slices.Clone(files)
	go func() {
		defer close(sizes)
		var last Size
		watchResize(ctx, func() bool {
			size, ok := GetSize(files...)
			if !ok {
				// A terminal may have no size until its first resize.
				return slices.ContainsFunc(files, IsTerminal)
			}
			if size != last {
				select {
				case sizes <- size:
					last = size
				case <-ctx.Done():
					return false
				}
			}
			return true
		})
	}()
	return sizes
}
