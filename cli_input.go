package cli

import "github.com/adrianliechti/go-cli/termtext"

// Input asks for one line. A bracketed paste inserts text with line breaks
// and tabs replaced by spaces. Only an explicit Enter submits the answer.
func Input(label, placeholder string) (string, error) {
	return withRawMode(func(p *prompt) (string, error) {
		return p.input(label, placeholder)
	})
}

func (p *prompt) input(label, placeholder string) (string, error) {
	prefix := markAsk() + " " + themeAccent(bold(label)) + "  "
	buffer := ""
	for {
		p.start()
		value := themeSubtle(singleLine(placeholder))
		if buffer != "" {
			value = themeText(tailText(buffer, p.width-termtext.Width(prefix)))
		}
		p.write("\r" + escClearLine + termtext.Truncate(prefix+value, p.width, "…"))

		event, err := p.read()
		if err != nil {
			return "", err
		}
		switch event.key {
		case keyEnter:
			if buffer == "" {
				buffer = placeholder
			}
			p.answered(label, buffer)
			return buffer, nil
		case keyPaste:
			buffer += singleLine(event.paste)
		case keyBackspace:
			buffer = termtext.TrimLast(buffer)
		case keyCtrlU:
			buffer = ""
		default:
			if event.char >= 32 {
				buffer += string(event.char)
			}
		}
	}
}

func MustInput(label, placeholder string) string {
	return must(Input(label, placeholder))
}
