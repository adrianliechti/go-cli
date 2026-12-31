package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/adrianliechti/go-cli"
	"github.com/adrianliechti/go-cli/ansi"
	"github.com/adrianliechti/go-cli/fuzzy"
	"github.com/adrianliechti/go-cli/markdown"
	"github.com/adrianliechti/go-cli/termtext"
	"github.com/adrianliechti/go-cli/tui"
)

// reader pages through a Markdown file and finds its headings.
type reader struct {
	title string
	text  markdown.Renderer
	lines []string
	page  tui.Scroll

	headings tui.List[string]
	finding  bool
}

func read(_ context.Context, cmd *cli.Command) error {
	path := cmd.Args().First()
	source, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	r := &reader{title: path, text: markdown.Renderer{Options: markdown.Options{Theme: markdown.DefaultTheme}}}
	for node := range markdown.Parse(string(source)).All() {
		if node.Kind == markdown.Heading {
			r.headings.Items = append(r.headings.Items, termtext.Sanitize(node.PlainText()))
		}
	}
	r.headings.Find = fuzzy.NewFunc(r.headings.Items, func(heading string) string { return heading }).Find

	terminal := tui.NewTerminal()
	if err := terminal.Start(); err != nil {
		return err
	}
	defer terminal.Stop()
	terminal.EnableMouse(true)
	terminal.SetTitle(path)
	for {
		width, height := terminal.Size()
		r.text.Width = max(width-2, 1)
		r.lines = r.text.Render(string(source))
		terminal.Render(r.render(width, height), nil)

		switch ev := (<-terminal.Events()).(type) {
		case tui.ResizeEvent:
			terminal.Resized(ev.Width, ev.Height)
		case tui.MouseEvent:
			if r.finding {
				r.headings.HandleMouse(ev)
			} else {
				r.page.HandleMouse(ev)
			}
		case tui.KeyEvent:
			if ev.Key == tui.KeyCtrl && ev.Rune == 'z' {
				if err := terminal.Suspend(); err != nil && !errors.Is(err, errors.ErrUnsupported) {
					return err
				}
			} else if !r.handleKey(ev) {
				return nil
			}
		}
	}
}

func (r *reader) handleKey(ev tui.KeyEvent) bool {
	switch {
	case ev.Key == tui.KeyCtrl && ev.Rune == 'c':
		return false
	case !r.finding && (ev.Key == tui.KeyEsc || ev.Rune == 'q'):
		return false
	case !r.finding && ev.Rune == '/':
		r.finding = true
		r.headings.Search("")
	case !r.finding:
		r.page.HandleKey(ev)
	case ev.Key == tui.KeyEsc:
		r.finding = false
	case ev.Key == tui.KeyEnter:
		r.finding = false
		r.jump(r.headings.Current())
	default:
		r.headings.HandleKey(ev)
	}
	return true
}

func (r *reader) jump(heading int) {
	if heading < 0 {
		return
	}
	for row, line := range r.lines {
		if strings.TrimLeft(termtext.Strip(line), "# ") == r.headings.Items[heading] {
			r.page.Offset = row
			return
		}
	}
}

func (r *reader) render(width, height int) []string {
	r.page.Resize(height-1, len(r.lines))
	from, to := r.page.Thumb()
	var frame []string
	for row := range r.page.Rows {
		line, bar := "", " "
		if index := r.page.Offset + row; index < len(r.lines) {
			line = r.lines[index]
		}
		if row >= from && row < to {
			bar = "┃"
		}
		frame = append(frame, termtext.Pad(line, width-1)+bar)
	}
	frame = append(frame, ansi.Reverse+termtext.Pad(fmt.Sprintf(" %s · / headings · q quit", r.title), width)+ansi.Reset)
	if !r.finding {
		return frame
	}

	area := tui.Center(50, 14, width, height)
	lines := []string{"› " + r.headings.Query, ""}
	for _, item := range r.headings.Visible(area.Height - 4) {
		line := termtext.Truncate(r.headings.Items[item], area.Width-4, "…")
		if item == r.headings.Current() {
			line = ansi.Reverse + termtext.Pad(line, area.Width-4) + ansi.Reset
		}
		lines = append(lines, line)
	}
	for len(lines) < area.Height-2 {
		lines = append(lines, "")
	}
	return tui.Overlay(frame, tui.Box(lines, "Headings", area.Width, ansi.Dim), area)
}
