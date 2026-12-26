//go:build unix

package tty

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

func watchResize(ctx context.Context, update func() bool) {
	changes := make(chan os.Signal, 1)
	// Subscribe before reading the initial size so a resize cannot slip by.
	signal.Notify(changes, syscall.SIGWINCH)
	defer signal.Stop(changes)
	for update() {
		select {
		case <-ctx.Done():
			return
		case <-changes:
		}
	}
}
