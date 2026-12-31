// Package tui runs full-screen terminal programs. A program reads events
// from a Terminal, changes its own state and draws lines of styled text.
//
// List, Scroll and Overlay cover the behavior that programs share. They have
// no look of their own.
package tui

// Event is a KeyEvent, PasteEvent, MouseEvent, FocusEvent or ResizeEvent.
type Event any

type Key int

const (
	KeyRune Key = iota
	KeyEnter
	KeyTab
	KeyBacktab
	KeyEsc
	KeyBackspace
	KeyDelete
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPgUp
	KeyPgDn
	KeyCtrl // a letter with Ctrl
)

// KeyEvent is a key press. Rune belongs to KeyRune and KeyCtrl.
type KeyEvent struct {
	Key   Key
	Rune  rune
	Alt   bool
	Shift bool
}

// PasteEvent is text that the terminal marked as pasted. Its line breaks are
// all "\n".
type PasteEvent struct {
	Text string
}

// FocusEvent tells that the window gained or lost focus.
type FocusEvent struct {
	Focused bool
}

type MouseKind int

const (
	MouseWheel MouseKind = iota
	MousePress
	MouseDrag
	MouseRelease
)

// MouseEvent is a turn of the wheel or an action with the left button. X and
// Y count from 1. WheelDelta is negative for up.
type MouseEvent struct {
	Kind       MouseKind
	WheelDelta int
	X          int
	Y          int
}

// ResizeEvent has to be passed to Terminal.Resized before the next Render.
type ResizeEvent struct {
	Width  int
	Height int
}
