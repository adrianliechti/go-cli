package cli

import (
	"os/exec"
	"os/user"
	"slices"
	"strconv"
	"testing"
)

func TestBrowserUserUnderSudo(t *testing.T) {
	u, err := user.Lookup("nobody")
	if err != nil {
		t.Skip("need a non-root account")
	}
	t.Setenv("DISPLAY", ":42")
	t.Setenv("HOME", "/root")
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/0")

	cmd := exec.Command("xdg-open", "https://example.org")
	if err := configureBrowserUser(cmd, 0, u.Uid); err != nil {
		t.Fatal(err)
	}
	cred := cmd.SysProcAttr.Credential
	if strconv.Itoa(int(cred.Uid)) != u.Uid || strconv.Itoa(int(cred.Gid)) != u.Gid {
		t.Fatalf("unexpected credentials: %+v", cred)
	}
	for _, want := range []string{
		"HOME=" + u.HomeDir, "USER=" + u.Username, "DISPLAY=:42",
		"XDG_RUNTIME_DIR=/run/user/" + u.Uid,
		"DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/" + u.Uid + "/bus",
	} {
		if !slices.Contains(cmd.Env, want) {
			t.Errorf("missing %q in %v", want, cmd.Env)
		}
	}
}

func TestBrowserUserWithoutSudo(t *testing.T) {
	for _, tc := range []struct {
		euid    int
		sudoUID string
	}{{1000, ""}, {1000, "1001"}, {0, ""}, {0, "0"}} {
		cmd := exec.Command("xdg-open", "https://example.org")
		if err := configureBrowserUser(cmd, tc.euid, tc.sudoUID); err != nil {
			t.Fatal(err)
		}
		if cmd.SysProcAttr != nil || cmd.Env != nil {
			t.Errorf("unexpected user change for %+v", tc)
		}
	}
}

func TestBrowserRejectsInvalidSudoUID(t *testing.T) {
	cmd := exec.Command("xdg-open", "https://example.org")
	if err := configureBrowserUser(cmd, 0, "invalid"); err == nil {
		t.Fatal("expected an invalid SUDO_UID to stop the launch")
	}
}
