package cli

import "github.com/adrianliechti/go-cli/internal/keys"

// Confirm accepts y, n or Enter for the default. Bracketed pastes are ignored.
func Confirm(label string, defaultValue bool) (bool, error) {
	return withRawMode(func(p *prompt) (bool, error) {
		return p.confirm(label, defaultValue)
	})
}

func (p *prompt) confirm(label string, defaultValue bool) (bool, error) {
	hint := "(y/N)"
	if defaultValue {
		hint = "(Y/n)"
	}
	p.start()
	p.write("\r" + escClearRight + markAsk() + " " + themeAccent(bold(label)) + " " + themeSubtle(hint) + "  ")

	for {
		event, err := p.read()
		if err != nil {
			return false, err
		}
		switch {
		case event.Key == keys.Enter:
			p.answered(label, yesNo(defaultValue))
			return defaultValue, nil
		case event.Char == 'y' || event.Char == 'Y':
			p.answered(label, "yes")
			return true, nil
		case event.Char == 'n' || event.Char == 'N':
			p.answered(label, "no")
			return false, nil
		}
	}
}

func MustConfirm(label string, defaultValue bool) bool {
	return must(Confirm(label, defaultValue))
}

func yesNo(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}
