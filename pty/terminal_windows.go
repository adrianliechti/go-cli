package pty

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Supported reports whether this platform has terminals for programs.
const Supported = true

// Windows versions before 1809 have no pseudo consoles.
var createConsole = windows.NewLazySystemDLL("kernel32.dll").NewProc("CreatePseudoConsole")

type device struct {
	in, out *os.File

	mu      sync.Mutex
	console windows.Handle // 0 once closed
}

func startDevice(cmd *exec.Cmd, size Winsize) (*device, error) {
	if createConsole.Find() != nil {
		return nil, ErrUnsupported
	}
	theirIn, in, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	out, theirOut, err := os.Pipe()
	if err != nil {
		theirIn.Close()
		in.Close()
		return nil, err
	}
	d := &device{in: in, out: out}
	err = windows.CreatePseudoConsole(coord(size), windows.Handle(theirIn.Fd()), windows.Handle(theirOut.Fd()), 0, &d.console)
	// The console has its own copies. The output ends only without these.
	theirIn.Close()
	theirOut.Close()
	if err != nil {
		in.Close()
		out.Close()
		return nil, fmt.Errorf("pty: create console: %w", err)
	}
	if err := launch(cmd, d.console); err != nil {
		go d.drain()
		d.ended()
		in.Close()
		return nil, err
	}
	return d, nil
}

func coord(size Winsize) windows.Coord {
	clamp := func(n uint16) int16 { return int16(min(max(n, 1), 0x7fff)) }
	return windows.Coord{X: clamp(size.Cols), Y: clamp(size.Rows)}
}

// launch does what cmd.Start does, which cannot attach a program to a pseudo
// console (golang.org/issue/62708).
func launch(cmd *exec.Cmd, console windows.Handle) error {
	path, line, flags, err := program(cmd)
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	args, err := windows.UTF16PtrFromString(line)
	if err != nil {
		return err
	}
	var dir *uint16
	if cmd.Dir != "" {
		if dir, err = windows.UTF16PtrFromString(cmd.Dir); err != nil {
			return err
		}
	}
	var env []uint16
	for _, v := range cmd.Environ() {
		s, err := windows.UTF16FromString(v)
		if err != nil {
			return err
		}
		env = append(env, s...)
	}
	env = append(env, 0, 0)

	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return err
	}
	defer attrs.Delete()
	const pseudoConsole = 0x00020016 // PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE
	// The value is the handle itself and not a pointer to it.
	if err := attrs.Update(pseudoConsole, *(*unsafe.Pointer)(unsafe.Pointer(&console)), unsafe.Sizeof(console)); err != nil {
		return err
	}
	info := windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	info.Cb = uint32(unsafe.Sizeof(info))
	// Without the flag, the program could get the streams of this process.
	info.Flags = windows.STARTF_USESTDHANDLES
	flags |= windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_UNICODE_ENVIRONMENT

	var process windows.ProcessInformation
	if err := windows.CreateProcess(name, args, nil, nil, false, flags, &env[0], dir, &info.StartupInfo, &process); err != nil {
		return &os.PathError{Op: "start", Path: path, Err: err}
	}
	windows.CloseHandle(process.Thread)
	// Until then, no other process can get the same ID.
	defer windows.CloseHandle(process.Process)
	if cmd.Process, err = os.FindProcess(int(process.ProcessId)); err != nil {
		windows.TerminateProcess(process.Process, 1)
	}
	return err
}

// program returns what to start as os/exec would: a relative path starts at
// cmd.Dir, and may have no extension.
func program(cmd *exec.Cmd) (path, line string, flags uint32, err error) {
	if cmd.Err != nil {
		return "", "", 0, cmd.Err
	}
	path = cmd.Path
	if cmd.Dir != "" && !filepath.IsAbs(path) {
		path = filepath.Join(cmd.Dir, path)
	}
	if path, err = exec.LookPath(path); err != nil {
		return "", "", 0, err
	}
	args := cmd.Args
	if len(args) == 0 {
		args = []string{cmd.Path}
	}
	line = windows.ComposeCommandLine(args)
	if a := cmd.SysProcAttr; a != nil {
		if a.Token != 0 || a.ParentProcess != 0 || a.ProcessAttributes != nil || a.ThreadAttributes != nil || len(a.AdditionalInheritedHandles) > 0 {
			return "", "", 0, errors.New("pty: only CmdLine and CreationFlags of SysProcAttr work in a terminal")
		}
		if a.CmdLine != "" {
			line = a.CmdLine
		}
		flags = a.CreationFlags
	}
	return path, line, flags, nil
}

func (d *device) read(p []byte) (int, error)  { return d.out.Read(p) }
func (d *device) write(p []byte) (int, error) { return d.in.Write(p) }

func (d *device) resize(size Winsize) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.console == 0 {
		return os.ErrClosed
	}
	return windows.ResizePseudoConsole(d.console, coord(size))
}

// busy looks for a child process, as a console has no foreground program.
func (d *device) busy(pid int) bool {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if entry.ParentProcessID == uint32(pid) && entry.ProcessID != uint32(pid) {
			return true
		}
	}
	return false
}

// ended closes the console, which goes on without its program otherwise. That
// ends the output, and other programs that are still in the console. Older
// versions of Windows return only after someone has read the rest.
func (d *device) ended() {
	d.mu.Lock()
	console := d.console
	d.console = 0
	d.mu.Unlock()
	if console != 0 {
		windows.ClosePseudoConsole(console)
	}
}

func (d *device) close(process *os.Process, exited <-chan struct{}) error {
	go d.drain()
	go d.ended()
	select {
	case <-exited:
	case <-time.After(grace):
		_ = process.Kill()
	}
	return d.in.Close()
}

// drain drops the rest of the output, for ended to return. It closes the pipe
// only then, as that waits for a read that has begun.
func (d *device) drain() {
	_, _ = io.Copy(io.Discard, d.out)
	d.out.Close()
}
