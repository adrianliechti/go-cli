package tui

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var keySequences = map[string]KeyEvent{
	"A": {Key: KeyUp}, "B": {Key: KeyDown}, "C": {Key: KeyRight}, "D": {Key: KeyLeft},
	"1;3A": {Key: KeyUp, Alt: true}, "1;3B": {Key: KeyDown, Alt: true},
	"1;3C": {Key: KeyRight, Alt: true}, "1;3D": {Key: KeyLeft, Alt: true},
	"H": {Key: KeyHome}, "1~": {Key: KeyHome}, "7~": {Key: KeyHome},
	"F": {Key: KeyEnd}, "4~": {Key: KeyEnd}, "8~": {Key: KeyEnd},
	"Z": {Key: KeyBacktab}, "3~": {Key: KeyDelete}, "5~": {Key: KeyPgUp}, "6~": {Key: KeyPgDn},
	"2;2~": {Key: KeyCtrl, Rune: 'v'}, // Shift+Insert pastes
}

// decodeKey reads what follows "ESC [": a plain sequence, or a key with
// modifiers in the encodings of Kitty ("13;2u") and xterm ("27;2;13~").
// See https://sw.kovidgoyal.net/kitty/keyboard-protocol/.
func decodeKey(seq string) (KeyEvent, bool) {
	if key, ok := keySequences[seq]; ok {
		return key, true
	}
	parts := strings.Split(seq[:len(seq)-1], ";")
	codes, modifiers := parts[0], "1"
	switch final := seq[len(seq)-1]; {
	case final == 'u' && len(parts) == 1:
	case final == 'u' && len(parts) == 2:
		modifiers = parts[1]
	case final == '~' && len(parts) == 3 && parts[0] == "27":
		codes, modifiers = parts[2], parts[1]
	default:
		return KeyEvent{}, false
	}

	// Releasing a key must not act a second time.
	modifiers, action, typed := strings.Cut(modifiers, ":")
	repeated := action == "2"
	if typed && action != "1" && !repeated {
		return KeyEvent{}, false
	}
	m, err := strconv.Atoi(modifiers)
	if err != nil || m < 1 || m > 256 {
		return KeyEvent{}, false
	}
	m = (m - 1) & 63 // without Caps Lock and Num Lock
	shift, alt, ctrl := m&1 != 0, m&2 != 0, m&4 != 0
	if m > 7 { // Super, Hyper or Meta
		return KeyEvent{}, false
	}

	keys := strings.Split(codes, ":")
	code, ok := keyCode(keys[0])
	if !ok || len(keys) > 3 {
		return KeyEvent{}, false
	}
	if ctrl && code > 0x7f && len(keys) == 3 {
		// On other keyboard layouts a shortcut goes by the physical key.
		if code, ok = keyCode(keys[2]); !ok {
			return KeyEvent{}, false
		}
	}

	key := KeyEvent{Alt: alt, Shift: shift}
	switch code {
	case 13, 57414: // Enter, also on the keypad
		key.Key = KeyEnter
	case 27:
		key.Key = KeyEsc
	case 9:
		key.Key = KeyTab
		if shift {
			key.Key = KeyBacktab
		}
	case 127:
		key.Key = KeyBackspace
	default:
		if unicode.IsControl(code) || code >= 57344 && code <= 63743 {
			return KeyEvent{}, false
		}
		if !ctrl {
			key.Rune = code
			return key, true
		}
		code = unicode.ToLower(code)
		if code == 'v' && repeated {
			return KeyEvent{}, false // holding the keys must not paste again
		}
		return KeyEvent{Key: KeyCtrl, Rune: code, Alt: alt, Shift: shift && code != 'v'}, true
	}
	// Ctrl+Enter must not act like Enter.
	return key, !ctrl
}

func keyCode(s string) (rune, bool) {
	n, err := strconv.Atoi(s)
	return rune(n), err == nil && n >= 0 && n <= utf8.MaxRune && utf8.ValidRune(rune(n))
}
