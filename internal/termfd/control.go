// Package termfd runs terminal operations on open files.
package termfd

import "os"

// Control holds a reference to the descriptor across the ioctl. File.Fd can
// race with Close and can also switch a pollable file back to blocking I/O.
func Control(f *os.File, op func(int) error) error {
	conn, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var opErr error
	if err := conn.Control(func(fd uintptr) { opErr = op(int(fd)) }); err != nil {
		// Control couldn't acquire the file because Close won the race.
		return os.ErrClosed
	}
	return opErr
}
