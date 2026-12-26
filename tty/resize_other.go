//go:build !unix

package tty

import (
	"context"
	"time"
)

func watchResize(ctx context.Context, update func() bool) {
	// Windows reports the visible window on the console output handle.
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for update() {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
