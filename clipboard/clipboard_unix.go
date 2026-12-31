//go:build unix && !darwin

package clipboard

import (
	"bytes"
	"errors"
	"net/url"
	"os"
	"slices"
	"strings"
)

func forwardedDisplay() bool { return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" }

var errNoDisplay = errors.New("no display to share a clipboard with")

func read() (Content, error) {
	content, err := readDisplay()
	// WSL can have tools and a display that never see what Windows copies.
	if content.empty() && wsl() && !ssh() {
		windows, windowsErr := readPowerShell()
		if windowsErr != nil {
			return Content{}, join(err, windowsErr)
		}
		return windows, nil
	}
	return content, err
}

func write(text string) error {
	err := writeDisplay(text)
	if err != nil && wsl() && !ssh() {
		if windowsErr := writePowerShell(text); windowsErr != nil {
			return join(err, windowsErr)
		}
		return nil
	}
	return err
}

func readDisplay() (Content, error) {
	var failures []error
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		content, err := readOffers([]string{"wl-paste", "--list-types"}, "wl-paste", "--no-newline", "--type")
		if err == nil {
			return content, nil
		}
		failures = append(failures, err)
	}
	if os.Getenv("DISPLAY") != "" {
		content, err := readOffers([]string{"xclip", "-selection", "clipboard", "-o", "-t", "TARGETS"},
			"xclip", "-selection", "clipboard", "-o", "-t")
		if err == nil {
			return content, nil
		}
		failures = append(failures, err)
		text, err := output("xsel", "--clipboard", "--output")
		if err == nil {
			return Content{Text: string(text)}, nil
		}
		failures = append(failures, err)
	}
	if len(failures) == 0 {
		return Content{}, errNoDisplay
	}
	return Content{}, join(failures...)
}

func writeDisplay(text string) error {
	var failures []error
	try := func(name string, args ...string) bool {
		err := input(text, name, args...)
		failures = append(failures, err)
		return err == nil
	}
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		// Left alone, wl-copy guesses the type, and few programs paste JSON.
		if try("wl-copy", "--type", "text/plain") {
			return nil
		}
	}
	if os.Getenv("DISPLAY") != "" {
		if try("xclip", "-selection", "clipboard") || try("xsel", "--clipboard", "--input") {
			return nil
		}
	}
	if len(failures) == 0 {
		return errNoDisplay
	}
	return join(failures...)
}

var (
	imageTypes = []string{"image/png", "image/jpeg", "image/webp", "image/gif"}
	textTypes  = []string{"UTF8_STRING", "text/plain;charset=utf-8", "text/plain", "STRING", "TEXT"}
)

// readOffers picks from the types on offer, and never asks for another one:
// some programs then answer with text and call it an image. The type becomes
// the last argument of get.
func readOffers(list []string, get ...string) (Content, error) {
	out, err := output(list[0], list[1:]...)
	if err != nil {
		if nothingCopied(err) {
			return Content{}, nil
		}
		return Content{}, err
	}
	offers := strings.Fields(string(out))
	fetch := func(types ...string) ([]byte, error) {
		for _, name := range types {
			i := slices.IndexFunc(offers, func(offer string) bool { return strings.EqualFold(offer, name) })
			if i >= 0 {
				return output(get[0], append(get[1:len(get):len(get)], offers[i])...)
			}
		}
		return nil, nil
	}

	if list, err := fetch("text/uri-list"); err == nil {
		if files := filesOf(string(list)); len(files) > 0 {
			return Content{Files: files}, nil
		}
	}
	image, imageErr := fetch(imageTypes...)
	text, textErr := fetch(textTypes...)
	content := Content{Text: string(text), Image: image}
	if textErr != nil {
		content.Text = ""
	}
	if imageErr != nil {
		content.Image = nil
	}
	if err := join(imageErr, textErr); err != nil && content.empty() && !nothingCopied(err) {
		return Content{}, err
	}
	return content, nil
}

// An empty clipboard is an error for the tools.
func nothingCopied(err error) bool {
	for _, message := range []string{"Nothing is copied", "No selection", "not available"} {
		if strings.Contains(err.Error(), message) {
			return true
		}
	}
	return false
}

// filesOf returns the paths in a text/uri-list if it has nothing but files.
func filesOf(list string) []string {
	var files []string
	for line := range strings.Lines(list) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		uri, err := url.Parse(line)
		if err != nil || uri.Scheme != "file" || uri.Path == "" {
			return nil
		}
		files = append(files, uri.Path)
	}
	return files
}

func wsl() bool {
	if os.Getenv("WSL_DISTRO_NAME") != "" || os.Getenv("WSL_INTEROP") != "" {
		return true
	}
	version, _ := os.ReadFile("/proc/version")
	version = bytes.ToLower(version)
	return bytes.Contains(version, []byte("microsoft")) || bytes.Contains(version, []byte("wsl"))
}

// Linux has its own names for the files of Windows.
func localPath(path string) string {
	if local, err := output("wslpath", "-u", path); err == nil {
		return strings.TrimSpace(string(local))
	}
	return path
}
