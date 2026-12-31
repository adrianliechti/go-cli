package pty

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Bash can print a new job's PID while the forked child still has the shell's
// signal handlers. A SIGHUP forwarded then can be lost at exec. Give new jobs
// time to exec before hanging up the shell. A shell builtin may never exec, so
// bound the wait.
func waitForJobExec(shell int) {
	children, err := os.ReadFile(fmt.Sprintf("/proc/%[1]d/task/%[1]d/children", shell))
	if err != nil {
		return
	}
	deadline := time.Now().Add(100 * time.Millisecond)
	for pid := range strings.FieldsSeq(string(children)) {
		for forkedOnly(pid) {
			if time.Now().After(deadline) {
				return
			}
			time.Sleep(time.Millisecond)
		}
	}
}

// forkedOnly reports whether a process has not replaced its parent's program yet.
func forkedOnly(pid string) bool {
	stat, err := os.ReadFile("/proc/" + pid + "/stat")
	if err != nil {
		return false
	}
	// The name in parentheses may contain anything. The seventh field after it holds the flags.
	fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
	if len(fields) < 7 {
		return false
	}
	flags, _ := strconv.ParseUint(fields[6], 10, 64)
	const forkNoExec = 0x40 // PF_FORKNOEXEC in Linux's sched.h
	return flags&forkNoExec != 0
}
