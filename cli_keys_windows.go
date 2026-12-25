package cli

import (
	"os"

	"golang.org/x/sys/windows"
)

func moreInput(f *os.File) bool {
	state, err := windows.WaitForSingleObject(windows.Handle(f.Fd()), 35)
	return err == nil && state == windows.WAIT_OBJECT_0
}
