//go:build unix

package tui

import (
	"os"
	"os/signal"
	"syscall"
	"time"
)

const canSuspend = true

// stopProcess returns once the program runs again.
func stopProcess() {
	continued := make(chan os.Signal, 1)
	signal.Notify(continued, syscall.SIGCONT)
	defer signal.Stop(continued)
	// The whole group stops, like with the key: the shell can have started
	// the program through another one.
	if syscall.Kill(0, syscall.SIGTSTP) != nil {
		return
	}
	select {
	case <-continued:
	case <-time.After(200 * time.Millisecond):
		// The system drops the signal if there is no shell to continue it.
	}
	// The size can have changed, which only programs in the foreground hear.
	_ = syscall.Kill(os.Getpid(), syscall.SIGWINCH)
}
