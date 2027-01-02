package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/adrianliechti/go-cli/fuzzy"
	"github.com/adrianliechti/go-cli/internal/keys"
	"github.com/adrianliechti/go-cli/termtext"
)

// fileEntry represents a file or directory in the browser
type fileEntry struct {
	name  string
	path  string
	isDir bool
}

// isRootDir checks if a path is a root directory (cross-platform)
func isRootDir(path string) bool {
	if runtime.GOOS == "windows" {
		// On Windows, root looks like "C:\" or "C:/"
		if len(path) == 3 && path[1] == ':' && (path[2] == '\\' || path[2] == '/') {
			return true
		}
		// Also handle "C:" without trailing slash
		if len(path) == 2 && path[1] == ':' {
			return true
		}
		return false
	}
	return path == "/"
}

func fileEntries(dir string, types []string) []fileEntry {
	var dirs, files []fileEntry
	entries, _ := os.ReadDir(dir)
	for _, f := range entries {
		name := f.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		entry := fileEntry{name: name, path: filepath.Join(dir, name), isDir: f.IsDir()}
		if f.IsDir() {
			dirs = append(dirs, entry)
			continue
		}
		ext := filepath.Ext(name)
		if len(types) == 0 || slices.ContainsFunc(types, func(t string) bool { return strings.EqualFold(t, ext) }) {
			files = append(files, entry)
		}
	}
	byName := func(a, b fileEntry) int {
		return strings.Compare(fuzzy.Normalize(a.name), fuzzy.Normalize(b.name))
	}
	slices.SortFunc(dirs, byName)
	slices.SortFunc(files, byName)
	if !isRootDir(dir) {
		dirs = slices.Insert(dirs, 0, fileEntry{name: "..", path: filepath.Dir(dir), isDir: true})
	}
	return append(dirs, files...)
}

func (e fileEntry) row(selected bool) string {
	name := termtext.Strip(e.name)
	prefix, icon, style := "  ", "  ", themeText
	if e.isDir {
		icon, style = "▸ ", themeAccent
		if name != ".." {
			name += "/"
		}
	}
	if selected {
		prefix, style = themeSuccess("> "), themeSuccess
	}
	return prefix + icon + style(name)
}

// File browses files in the current directory. Types is a list of allowed
// extensions including the dot, or nil for all files.
func File(label string, types []string) (string, error) {
	return withRawMode(func(p *prompt) (string, error) {
		return p.file(label, types)
	})
}

func (view *prompt) file(label string, types []string) (string, error) {
	view.write(escHideCursor)
	defer view.write(escShowCursor)
	home, _ := os.UserHomeDir()
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	prompt := themeAccent(bold(label))
	if len(types) > 0 {
		prompt += " " + themeSubtle("("+strings.Join(types, ", ")+")")
	}
	var filter string
	var cursor, offset int
	var all, entries []fileEntry
	navigate := func(path string) {
		dir, filter, cursor, offset = path, "", 0, 0
		all = fileEntries(dir, types)
		entries = all
	}
	search := func(query string) {
		filter, cursor, offset = query, 0, 0
		needle := fuzzy.Normalize(query)
		entries = nil
		for _, e := range all {
			if strings.Contains(fuzzy.Normalize(e.name), needle) {
				entries = append(entries, e)
			}
		}
	}

	navigate(dir)
	for {
		view.start()
		if view.height > 2 {
			view.line(prompt)
		}
		path := dir
		if home != "" && (dir == home || strings.HasPrefix(dir, home+string(os.PathSeparator))) {
			path = "~" + dir[len(home):]
		}
		if view.height > 3 {
			view.line(themeMuted("▸ ") + themeText(tailText(singleLine(termtext.Strip(path)), view.width-2)))
		}
		if filter != "" && view.height-view.lines > 1 {
			view.line(themeMuted("/ ") + themeText(tailText(filter, view.width-2)))
		}
		rows := min(12, max(1, view.height-view.lines-1))
		var end int
		offset, end = window(len(entries), cursor, offset, rows)
		for i := offset; i < end; i++ {
			view.line(entries[i].row(i == cursor))
		}
		if len(entries) == 0 {
			view.line(themeMuted("  (empty)"))
		}
		hint := "↑/↓ navigate • Enter select • ← parent • → enter dir • Type to filter • Esc clear"
		if len(entries) > rows {
			hint = pageInfo(offset, end, len(entries)) + " • " + hint
		}
		view.line(themeMuted(hint))

		event, err := view.read()
		if err != nil {
			return "", err
		}
		switch event.Key {
		case keys.Enter, keys.Right:
			if len(entries) == 0 {
				continue
			}
			entry := entries[cursor]
			if entry.isDir {
				navigate(entry.path)
			} else if event.Key == keys.Enter {
				result := entry.path
				view.clear()
				view.line(prompt)
				view.line(themeSuccess("> ") + themeText(tailText(singleLine(termtext.Strip(result)), view.width-2)))
				return result, nil
			}
		case keys.Up:
			cursor = max(0, cursor-1)
		case keys.Down:
			cursor = max(0, min(len(entries)-1, cursor+1))
		case keys.PageUp:
			cursor = max(0, cursor-rows)
		case keys.PageDown:
			cursor = max(0, min(len(entries)-1, cursor+rows))
		case keys.Left:
			if !isRootDir(dir) {
				navigate(filepath.Dir(dir))
			}
		case keys.Home:
			if home != "" {
				navigate(home)
			}
		case keys.Paste:
			search(filter + strings.Join(strings.Fields(event.Paste), " "))
		case keys.Backspace:
			search(termtext.TrimLast(filter))
		case keys.Escape, keys.CtrlU:
			search("")
		default:
			if event.Char >= 32 {
				search(filter + string(event.Char))
			}
		}
	}
}

func MustFile(label string, types []string) string {
	return must(File(label, types))
}
