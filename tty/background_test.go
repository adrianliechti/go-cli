package tty

import "testing"

func TestIsLight(t *testing.T) {
	for _, tt := range []struct {
		name, env          string
		light, known, want bool
	}{
		{"light answer before the variable", "15;0", true, true, true},
		{"dark answer before the variable", "0;15", false, true, false},
		{"light variable", "0;7", false, false, true},
		{"variable with three fields", "0;default;15", false, false, true},
		{"dark variable", "15;0", false, false, false},
		{"nothing known", "", false, false, false},
		{"one field", "15", false, false, false},
		{"invalid variable", "0;bad", false, false, false},
	} {
		if got := isLight(tt.env, func() (bool, bool) { return tt.light, tt.known }); got != tt.want {
			t.Errorf("%s: got %t", tt.name, got)
		}
	}
}

func TestParseBackground(t *testing.T) {
	for _, tt := range []struct {
		answer    string
		light, ok bool
	}{
		{"\x1b]11;rgb:ffff/ffff/ffff\a", true, true},
		{"\x1b]11;rgb:1616/1818/2121\x1b\\", false, true},
		{"\x1b]11;rgb:EE/ee/EE\a", true, true},
		{"\x1b]11;rgb:f/f/f\a", true, true},
		{"\x1b]11;rgb:111/222/333\a", false, true},
		{"\x1b]11;rgb:0000/ffff/0000\a", true, true}, // green is bright, blue is not
		{"\x1b]11;rgb:0000/0000/ffff\a", false, true},
		{"\x1b]10;rgb:0000/0000/0000\a\x1b]11;rgb:ff/ff/ff\a", true, true},
		{"\x1b]11;rgb:ffff/ffff/ffff", false, false},
		{"\x1b]11;rgb:ffff/ffff/ffff\x1b", false, false},
		{"\x1b]11;rgb:ffff/ffff\a", false, false},
		{"\x1b]11;rgb:ffff/ffff/\a", false, false},
		{"\x1b]11;rgb:ffff/ffff/nope\a", false, false},
		{"\x1b]11;rgb:ffff/ffff/ffff/ffff\a", false, false},
		{"\x1b]11;rgb:fffff/ffff/ffff\a", false, false},
		{"\x1b]10;rgb:ffff/ffff/ffff\a", false, false},
	} {
		if light, ok := parseBackground(tt.answer); light != tt.light || ok != tt.ok {
			t.Errorf("%q: got %t, %t", tt.answer, light, ok)
		}
	}
}
