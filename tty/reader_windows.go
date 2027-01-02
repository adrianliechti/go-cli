package tty

import (
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	peekConsoleInput = kernel32.NewProc("PeekConsoleInputW")
	readConsoleInput = kernel32.NewProc("ReadConsoleInputW")
)

// poller waits for a file together with an event, which Cancel sets.
type poller struct{ event windows.Handle }

func (p *poller) open() (err error) {
	p.event, err = windows.CreateEvent(nil, 1, 0, nil)
	return err
}

func (p *poller) cancel()      { windows.SetEvent(p.event) }
func (p *poller) close() error { return windows.CloseHandle(p.event) }

// wait reports whether f is ready. A negative duration waits for good.
func (p *poller) wait(f *os.File, d time.Duration) (ready bool, err error) {
	file := windows.Handle(f.Fd())
	var mode uint32
	if windows.GetConsoleMode(file, &mode) != nil {
		// Only a console can be waited for. Reads from files and pipes wait themselves.
		state, err := windows.WaitForSingleObject(p.event, 0)
		if state == windows.WAIT_OBJECT_0 {
			err = ErrCanceled
		}
		return err == nil, err
	}
	deadline := time.Now().Add(d)
	for {
		timeout := uint32(windows.INFINITE)
		if d >= 0 {
			timeout = uint32((max(0, time.Until(deadline)) + time.Millisecond - 1) / time.Millisecond)
		}
		switch state, err := windows.WaitForMultipleObjects([]windows.Handle{p.event, file}, false, timeout); {
		case err != nil:
			return false, err
		case state == windows.WAIT_OBJECT_0:
			return false, ErrCanceled
		case state != windows.WAIT_OBJECT_0+1:
			return false, nil // timeout
		}
		if mode&windows.ENABLE_LINE_INPUT != 0 || typed(file) {
			return true, nil
		}
	}
}

// typed reports whether the next event of a console in raw mode is a
// character. It drops an event that is not, such as a released key or a change
// of focus, which a read would skip and then keep on waiting.
func typed(console windows.Handle) bool {
	var event struct { // INPUT_RECORD with a KEY_EVENT_RECORD
		kind                         uint16
		down                         int32
		repeat, key, scan, character uint16
		control                      uint32
	}
	var n uint32
	ok, _, _ := peekConsoleInput.Call(uintptr(console), uintptr(unsafe.Pointer(&event)), 1, uintptr(unsafe.Pointer(&n)))
	const keyEvent = 1
	if ok == 0 || n > 0 && event.kind == keyEvent && event.character != 0 && event.down != 0 {
		return true // or an error, which the read reports
	}
	if n == 0 {
		return false
	}
	readConsoleInput.Call(uintptr(console), uintptr(unsafe.Pointer(&event)), 1, uintptr(unsafe.Pointer(&n)))
	return false
}
