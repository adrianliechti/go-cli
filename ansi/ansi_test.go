package ansi

import "testing"

func TestColor(t *testing.T) {
	for text, want := range map[string]Color{"#1a2B3c": {0x1a, 0x2b, 0x3c}, "ffffff": {255, 255, 255}, "#fffffff": {}, "#fff": {}, "nope": {}} {
		if got := Hex(text); got != want {
			t.Errorf("Hex(%q) = %v, want %v", text, got, want)
		}
	}
	if got := Hex("#0a0B0c").String(); got != "#0a0b0c" {
		t.Errorf("String = %q", got)
	}
	if got := Blend(Color{200, 0, 100}, Color{0, 100, 100}, 0.5); got != (Color{100, 50, 100}) {
		t.Errorf("Blend = %v", got)
	}
}

func TestSequences(t *testing.T) {
	defer func(saved bool) { trueColor = saved }(trueColor)
	trueColor = true
	if got := Fg(Color{1, 20, 255}); got != "\x1b[38;2;1;20;255m" {
		t.Errorf("Fg = %q", got)
	}
	trueColor = false
	for color, want := range map[Color]string{
		{0, 0, 0}: "\x1b[48;5;16m", {255, 255, 255}: "\x1b[48;5;231m", {128, 128, 128}: "\x1b[48;5;244m", {255, 0, 0}: "\x1b[48;5;196m",
	} {
		if got := Bg(color); got != want {
			t.Errorf("Bg(%v) = %q, want %q", color, got, want)
		}
	}
}

func TestHyperlinkRejectsCommandsAndUnknownSchemes(t *testing.T) {
	if got := Hyperlink("label", "file:///a%20b#L4"); got != "\x1b]8;;file:///a%20b#L4\x1b\\label\x1b]8;;\x1b\\" {
		t.Errorf("link = %q", got)
	}
	for _, destination := range []string{"javascript:alert(1)", "https://example.com/\x1b]52;c;payload\a", "file:relative", "https://", ""} {
		if got := Hyperlink("label", destination); got != "label" {
			t.Errorf("%q gives %q", destination, got)
		}
	}
}
