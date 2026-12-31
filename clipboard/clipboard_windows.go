package clipboard

import (
	"fmt"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func forwardedDisplay() bool { return false }

func localPath(path string) string { return path }

const (
	formatBitmap = 2
	formatText   = 13 // UTF-16
	formatFiles  = 15

	memoryMoveable = 2
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")

	openClipboard           = user32.NewProc("OpenClipboard")
	closeClipboard          = user32.NewProc("CloseClipboard")
	emptyClipboard          = user32.NewProc("EmptyClipboard")
	getClipboardData        = user32.NewProc("GetClipboardData")
	setClipboardData        = user32.NewProc("SetClipboardData")
	hasClipboardFormat      = user32.NewProc("IsClipboardFormatAvailable")
	registerClipboardFormat = user32.NewProc("RegisterClipboardFormatW")
	dragQueryFile           = shell32.NewProc("DragQueryFileW")
	globalAlloc             = kernel32.NewProc("GlobalAlloc")
	globalFree              = kernel32.NewProc("GlobalFree")
	globalLock              = kernel32.NewProc("GlobalLock")
	globalUnlock            = kernel32.NewProc("GlobalUnlock")
	globalSize              = kernel32.NewProc("GlobalSize")
	moveMemory              = kernel32.NewProc("RtlMoveMemory")
)

func read() (Content, error) {
	var content Content
	var bitmap bool
	name, err := windows.UTF16PtrFromString("PNG")
	if err != nil {
		return content, err
	}
	png, _, _ := registerClipboardFormat.Call(uintptr(unsafe.Pointer(name)))
	err = withClipboard(func() error {
		if content.Files = readFiles(); len(content.Files) > 0 {
			return nil
		}
		if text := readMemory(formatText); len(text) >= 2 {
			content.Text = windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&text[0])), len(text)/2))
		}
		content.Image = readMemory(png)
		found, _, _ := hasClipboardFormat.Call(formatBitmap)
		bitmap = found != 0 && len(content.Image) == 0
		return nil
	})
	if err != nil || !bitmap {
		return content, err
	}
	// .NET knows the many kinds of bitmaps.
	converted, err := readPowerShell()
	content.Image = converted.Image
	if content.empty() {
		return content, err
	}
	return content, nil
}

func write(text string) error {
	// The end of the text for other programs.
	units, err := windows.UTF16FromString(strings.ReplaceAll(text, "\x00", ""))
	if err != nil {
		return err
	}
	return withClipboard(func() error {
		if ok, _, err := emptyClipboard.Call(); ok == 0 {
			return fmt.Errorf("EmptyClipboard: %w", err)
		}
		size := uintptr(len(units) * 2)
		memory, _, err := globalAlloc.Call(memoryMoveable, size)
		if memory == 0 {
			return fmt.Errorf("GlobalAlloc: %w", err)
		}
		address, _, err := globalLock.Call(memory)
		if address == 0 {
			globalFree.Call(memory)
			return fmt.Errorf("GlobalLock: %w", err)
		}
		moveMemory.Call(address, uintptr(unsafe.Pointer(&units[0])), size)
		globalUnlock.Call(memory)
		// From here on the memory belongs to the system.
		if ok, _, err := setClipboardData.Call(formatText, memory); ok == 0 {
			globalFree.Call(memory)
			return fmt.Errorf("SetClipboardData: %w", err)
		}
		return nil
	})
}

// withClipboard waits its turn: only one program can open the clipboard, and
// some look at every change.
func withClipboard(use func() error) error {
	runtime.LockOSThread() // which owns the open clipboard
	defer runtime.UnlockOSThread()
	for deadline := time.Now().Add(timeout); ; time.Sleep(10 * time.Millisecond) {
		ok, _, err := openClipboard.Call(0)
		if ok != 0 {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("another program keeps the clipboard open: %w", err)
		}
	}
	defer closeClipboard.Call()
	return use()
}

func readMemory(format uintptr) []byte {
	memory, _, _ := getClipboardData.Call(format)
	if memory == 0 {
		return nil
	}
	size, _, _ := globalSize.Call(memory)
	address, _, _ := globalLock.Call(memory)
	if address == 0 || size == 0 {
		return nil
	}
	defer globalUnlock.Call(memory)
	data := make([]byte, size)
	moveMemory.Call(uintptr(unsafe.Pointer(&data[0])), address, size)
	return data
}

func readFiles() []string {
	drop, _, _ := getClipboardData.Call(formatFiles)
	if drop == 0 {
		return nil
	}
	count, _, _ := dragQueryFile.Call(drop, 0xFFFFFFFF, 0, 0)
	var files []string
	for i := range count {
		length, _, _ := dragQueryFile.Call(drop, i, 0, 0)
		path := make([]uint16, length+1)
		dragQueryFile.Call(drop, i, uintptr(unsafe.Pointer(&path[0])), length+1)
		files = append(files, windows.UTF16ToString(path))
	}
	return files
}
