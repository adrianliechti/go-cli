package pty

import (
	"bufio"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestForkedOnlyTellsAForkFromAStartedProgram(t *testing.T) {
	for name, tc := range map[string]struct {
		job    string
		forked bool
	}{
		"builtin": {"(while :; do :; done)", true},
		"program": {"sleep 60", false},
	} {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command("/bin/sh", "-c", tc.job+" & echo $!; wait")
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
				_ = cmd.Wait()
			})
			line, err := bufio.NewReader(out).ReadString('\n')
			if err != nil {
				t.Fatal(err)
			}
			pid := strings.TrimSpace(line)
			for deadline := time.Now().Add(5 * time.Second); !tc.forked && forkedOnly(pid) && time.Now().Before(deadline); {
				time.Sleep(time.Millisecond)
			}
			if got := forkedOnly(pid); got != tc.forked {
				t.Fatalf("forkedOnly = %v, want %v", got, tc.forked)
			}
		})
	}
}
