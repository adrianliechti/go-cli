package clipboard

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// A program without a console would open a window for each tool.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}
