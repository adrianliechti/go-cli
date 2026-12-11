//go:build linux

package cli

import (
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"strings"
	"syscall"
)

func openBrowser(url string) error {
	providers := []string{"xdg-open", "x-www-browser", "www-browser", "wslview"}

	for _, provider := range providers {
		path, err := exec.LookPath(provider)
		if err != nil {
			continue
		}

		cmd := exec.Command(path, url)
		if err := configureBrowserUser(cmd, os.Geteuid(), os.Getenv("SUDO_UID")); err != nil {
			return err
		}
		return cmd.Run()
	}

	return &exec.Error{Name: strings.Join(providers, ","), Err: exec.ErrNotFound}
}

// Under sudo, only the opener should run as the desktop user.
func configureBrowserUser(cmd *exec.Cmd, euid int, sudoUID string) error {
	if euid != 0 || sudoUID == "" || sudoUID == "0" {
		return nil
	}

	uid, err := strconv.ParseUint(sudoUID, 10, 32)
	if err != nil {
		return err
	}
	u, err := user.LookupId(sudoUID)
	if err != nil {
		return err
	}
	gid, err := strconv.ParseUint(u.Gid, 10, 32)
	if err != nil {
		return err
	}

	cmd.SysProcAttr = &syscall.SysProcAttr{
		Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)},
	}
	runtimeDir := "/run/user/" + u.Uid
	cmd.Env = []string{
		"HOME=" + u.HomeDir, "USER=" + u.Username, "LOGNAME=" + u.Username,
		"XDG_RUNTIME_DIR=" + runtimeDir,
		"DBUS_SESSION_BUS_ADDRESS=unix:path=" + runtimeDir + "/bus",
	}
	for _, key := range []string{"PATH", "LANG", "DISPLAY", "XAUTHORITY", "WAYLAND_DISPLAY", "XDG_CURRENT_DESKTOP"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	return nil
}
