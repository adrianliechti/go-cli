package tty

import (
	"errors"
	"io"
	"os"
	"sync"
	"time"
)

// ErrCanceled is returned by a read after Cancel.
var ErrCanceled = errors.New("read canceled")

// Reader reads from a terminal and other input that can keep a program waiting.
// Unlike a read from the file itself, one that waits can be called off, so that
// it does not take the next key from whoever reads after it.
//
// On platforms other than Unix and Windows, Cancel does not end a read that
// already waits. The same is true for a pipe on Windows and for a line of which
// the user typed a part there.
type Reader struct {
	file   *os.File
	poller poller
	cancel func()
}

// NewReader returns a reader for f, which stays open when the reader is closed.
func NewReader(f *os.File) (*Reader, error) {
	r := &Reader{file: f}
	if err := r.poller.open(); err != nil {
		return nil, err
	}
	r.cancel = sync.OnceFunc(r.poller.cancel)
	return r, nil
}

// Read waits for input and returns what there is.
func (r *Reader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if _, err := r.poller.wait(r.file, -1); err != nil {
		return 0, err
	}
	n, err := r.file.Read(p)
	if n == 0 && err == nil {
		err = io.ErrNoProgress
	}
	return n, err
}

// Wait reports whether there is something to read, waiting for it up to d.
func (r *Reader) Wait(d time.Duration) bool {
	ready, err := r.poller.wait(r.file, d)
	return ready && err == nil
}

// Cancel ends a read that waits and lets all later ones fail with ErrCanceled.
// It can be called more than once and from any goroutine, but not after Close.
func (r *Reader) Cancel() { r.cancel() }

// Close releases the reader once nothing uses it any more.
func (r *Reader) Close() error {
	r.cancel()
	return r.poller.close()
}

// Fd returns the descriptor of the file, for programs that look for a terminal.
func (r *Reader) Fd() uintptr { return r.file.Fd() }
