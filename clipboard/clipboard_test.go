package clipboard

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// alone removes every sign of a desktop, a multiplexer or another machine.
func alone(t *testing.T) {
	t.Helper()
	for _, name := range []string{"DISPLAY", "WAYLAND_DISPLAY", "TMUX", "STY", "SSH_CONNECTION", "SSH_TTY", "WSL_DISTRO_NAME", "WSL_INTEROP"} {
		t.Setenv(name, "")
	}
}

func TestSequence(t *testing.T) {
	alone(t)
	if got := sequence("hello"); got != "\x1b]52;c;aGVsbG8=\a" {
		t.Errorf("sequence = %q", got)
	}

	t.Setenv("STY", "1.pts")
	text := strings.Repeat("hello 世界 ", 200)
	var joined strings.Builder
	for part := range strings.SplitSeq(sequence(text), "\x1b\\") {
		if len(part) > 254 {
			t.Fatalf("GNU screen gets %d bytes at once", len(part))
		}
		joined.WriteString(strings.TrimPrefix(part, "\x1bP"))
	}
	if want := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\a"; joined.String() != want {
		t.Errorf("GNU screen joins %q", joined.String())
	}

	t.Setenv("TMUX", "/tmp/tmux")
	if got := sequence("hello"); got != "\x1bPtmux;\x1b\x1b]52;c;aGVsbG8=\a\x1b\\" {
		t.Errorf("sequence in tmux = %q", got)
	}
}

func TestRemoteUsesOnlyTheTerminal(t *testing.T) {
	alone(t)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("SSH_CONNECTION", "192.0.2.1 1 192.0.2.2 22")

	if _, err := Read(); !errors.Is(err, ErrRemote) {
		t.Errorf("Read = %v", err)
	}
	var terminal bytes.Buffer
	if confirmed, err := Write("hello", &terminal); confirmed || err != nil {
		t.Errorf("Write = %v, %v", confirmed, err)
	}
	if terminal.String() != "\x1b]52;c;aGVsbG8=\a" {
		t.Errorf("terminal got %q", terminal.String())
	}

	terminal.Reset()
	_, err := Write(strings.Repeat("x", maxSequence+1), &terminal)
	if !errors.Is(err, ErrRemote) || !strings.Contains(err.Error(), "too much text") || terminal.Len() > 0 {
		t.Errorf("large Write = %v, terminal got %d bytes", err, terminal.Len())
	}
	if _, err := Write("hello", nil); !errors.Is(err, ErrRemote) {
		t.Errorf("Write without a terminal = %v", err)
	}
}

// TestSystem replaces what is on the clipboard, so it has to be asked for.
func TestSystem(t *testing.T) {
	if os.Getenv("TEST_CLIPBOARD") == "" {
		t.Skip("set TEST_CLIPBOARD=1 to use the clipboard of this system")
	}
	for _, name := range []string{"TMUX", "SSH_CONNECTION", "SSH_TTY"} {
		t.Setenv(name, "")
	}
	// Programs started outside of a terminal often have no locale.
	t.Setenv("LANG", "")
	t.Setenv("LC_ALL", "")

	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	picture := filepath.Join(directory, "a picture ü.png")
	writePicture(t, picture)

	for name, text := range map[string]string{
		"plain":   "hello",
		"unicode": "Zürich 世界 👩‍💻",
		"lines":   "one\n\n\ttwo  \n",
		"json":    `{"a": "b"}`,
		"script":  "#!/bin/sh\necho 'x' \"$HOME\" `date` %PATH%\n",
		"large":   strings.Repeat("0123456789 äöü\n", 20_000),
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			if confirmed, err := Write(text, nil); !confirmed || err != nil {
				t.Fatalf("Write = %v, %v", confirmed, err)
			}
			written := time.Since(start)
			content, err := Read()
			t.Logf("write %s, read %s", written, time.Since(start)-written)
			if err != nil || content.Text != text || content.Files != nil || len(content.Image) != 0 {
				t.Fatalf("Read = %d files, %d bytes of text, %d of image, %v; want %d bytes of text",
					len(content.Files), len(content.Text), len(content.Image), err, len(text))
			}
		})
	}

	t.Run("image", func(t *testing.T) {
		copyWith(t, "image", picture)
		content, err := Read()
		if err != nil || content.Text != "" || content.Files != nil {
			t.Fatalf("Read = %q, %q, %v", content.Text, content.Files, err)
		}
		checkPicture(t, content.Image)
	})

	t.Run("files", func(t *testing.T) {
		copyWith(t, "files", picture)
		content, err := Read()
		if err != nil || len(content.Files) != 1 || content.Text != "" || len(content.Image) != 0 {
			t.Fatalf("Read = %q, %q, %d bytes of image, %v; want %q", content.Files, content.Text, len(content.Image), err, picture)
		}
		// Systems have more than one way to write the same name.
		want, wantErr := os.Stat(picture)
		got, gotErr := os.Stat(content.Files[0])
		if wantErr != nil || gotErr != nil || !os.SameFile(want, got) {
			t.Fatalf("file = %q, %v; want %q, %v", content.Files[0], gotErr, picture, wantErr)
		}
	})
}

func writePicture(t *testing.T, path string) {
	t.Helper()
	picture := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	picture.Set(1, 1, color.NRGBA{R: 255, A: 255})
	var data bytes.Buffer
	if err := png.Encode(&data, picture); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func checkPicture(t *testing.T, data []byte) {
	t.Helper()
	picture, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("%d bytes of image: %v", len(data), err)
	}
	if r, g, b, _ := picture.At(1, 1).RGBA(); picture.Bounds().Size() != (image.Point{X: 3, Y: 2}) || r>>8 < 200 || g>>8 > 80 || b>>8 > 80 {
		t.Errorf("image is %v with %v", picture.Bounds(), picture.At(1, 1))
	}
}

// copyWith copies like another program, an image or the file itself.
func copyWith(t *testing.T, kind, path string) {
	t.Helper()
	var cmd *exec.Cmd
	switch {
	case runtime.GOOS == "windows":
		script := map[string]string{
			"image":      `Add-Type -AssemblyName System.Windows.Forms, System.Drawing; [System.Windows.Forms.Clipboard]::SetImage([System.Drawing.Image]::FromFile($env:COPY))`,
			"files":      `Set-Clipboard -LiteralPath $env:COPY`,
			"both files": `Set-Clipboard -LiteralPath $env:COPY, $env:OTHER`,
		}[kind]
		cmd = exec.Command("powershell.exe", "-NoProfile", "-Sta", "-Command", script)
	case runtime.GOOS == "darwin":
		script := map[string]string{
			// As TIFF, like most programs of the system.
			"image": `$.NSPasteboard.generalPasteboard.setDataForType($.NSImage.alloc.initWithContentsOfFile(path).TIFFRepresentation, "public.tiff")`,
			"files": `$.NSPasteboard.generalPasteboard.writeObjects($.NSArray.arrayWithObject($.NSURL.fileURLWithPath(path)))`,
		}[kind]
		cmd = exec.Command("osascript", "-l", "JavaScript", "-e", `ObjC.import("AppKit");
			const path = $.NSProcessInfo.processInfo.environment.objectForKey("COPY");
			$.NSPasteboard.generalPasteboard.clearContents;`+script)
	default:
		mime, data := "image/png", ""
		if kind == "files" {
			mime, data = "text/uri-list", "file://"+strings.NewReplacer(" ", "%20", "ü", "%C3%BC").Replace(path)+"\r\n"
		} else if file, err := os.ReadFile(path); err == nil {
			data = string(file)
		}
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			cmd = exec.Command("wl-copy", "--type", mime)
		} else {
			cmd = exec.Command("xclip", "-selection", "clipboard", "-t", mime)
		}
		cmd.Stdin = strings.NewReader(data)
		cmd.Env = os.Environ()
		if err := cmd.Run(); err != nil { // its output would stay open
			t.Fatal(err)
		}
		return
	}
	cmd.Env = append(os.Environ(), "COPY="+path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if runtime.GOOS != "darwin" {
		return
	}
	// About one of 100 copies leaves nothing on the clipboard of macOS, also
	// for other programs.
	const types = `ObjC.import("AppKit"); $.NSPasteboard.generalPasteboard.types.count`
	count, err := exec.Command("osascript", "-l", "JavaScript", "-e", types).Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(count)) == "0" {
		t.Logf("copying again, as the clipboard is empty after %q", out)
		copyWith(t, kind, path)
	}
}
