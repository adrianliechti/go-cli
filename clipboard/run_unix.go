//go:build unix

package clipboard

import (
	"os/exec"
	"syscall"
)

// Some tools stay to serve the text. They must not stop with Ctrl+Z, end
// with the terminal or keep the working directory in use. WSL also cannot
// start Windows programs from every directory.
func detach(cmd *exec.Cmd) {
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
