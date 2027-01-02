//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package tty

import (
	"os"
	"time"

	"golang.org/x/sys/unix"

	"github.com/adrianliechti/go-cli/internal/termfd"
)

// poller waits for a file together with a pipe, which Cancel closes.
type poller struct{ r, w *os.File }

func (p *poller) open() (err error) {
	p.r, p.w, err = os.Pipe()
	return err
}

func (p *poller) cancel()      { p.w.Close() }
func (p *poller) close() error { return p.r.Close() }

// wait reports whether f is ready. A negative duration waits for good.
func (p *poller) wait(f *os.File, d time.Duration) (ready bool, err error) {
	deadline := time.Now().Add(d)
	// Holding on to both descriptors keeps Close from giving them to other files.
	err = termfd.Control(f, func(file int) error {
		return termfd.Control(p.r, func(pipe int) error {
			for {
				var canceled bool
				var err error
				ready, canceled, err = poll(file, pipe, d)
				switch {
				case canceled:
					return ErrCanceled
				case err != unix.EINTR:
					return err
				case d >= 0:
					d = max(0, time.Until(deadline))
				}
			}
		})
	})
	return ready, err
}
