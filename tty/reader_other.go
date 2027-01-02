//go:build !aix && !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !solaris && !windows

package tty

import (
	"os"
	"sync/atomic"
	"time"
)

type poller struct{ canceled atomic.Bool }

func (p *poller) open() error  { return nil }
func (p *poller) cancel()      { p.canceled.Store(true) }
func (p *poller) close() error { return nil }

func (p *poller) wait(_ *os.File, d time.Duration) (bool, error) {
	if p.canceled.Load() {
		return false, ErrCanceled
	}
	return d < 0, nil
}
