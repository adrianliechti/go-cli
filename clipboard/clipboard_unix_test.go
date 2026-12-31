//go:build unix && !darwin

package clipboard

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// tools puts shell scripts in the place of the real ones. Each one adds its
// name and first argument to the returned log.
func tools(t *testing.T, scripts map[string]string) (calls func() string) {
	t.Helper()
	alone(t)
	directory := t.TempDir()
	log := filepath.Join(directory, "log")
	for name, script := range scripts {
		script = "#!/bin/sh\necho \"" + name + " $1\" >> '" + log + "'\n" + script + "\n"
		if err := os.WriteFile(filepath.Join(directory, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", directory)
	return func() string {
		data, _ := os.ReadFile(log)
		os.Remove(log)
		return strings.TrimSpace(string(data))
	}
}

func TestReadOffers(t *testing.T) {
	const tool = `for type; do :; done
case "$type" in
--list-types|TARGETS) printf '%s\n' $OFFERS ;;
image/png) printf PNG ;;
image/jpeg) printf JPEG ;;
text/uri-list) printf "$LIST" ;;
*) printf 'text as %s' "$type" ;;
esac`
	for name, test := range map[string]struct {
		offers, list string
		want         Content
	}{
		"text":            {offers: "text/html text/plain", want: Content{Text: "text as text/plain"}},
		"best text":       {offers: "TEXT STRING text/plain UTF8_STRING", want: Content{Text: "text as UTF8_STRING"}},
		"charset":         {offers: "text/plain text/plain;charset=UTF-8", want: Content{Text: "text as text/plain;charset=UTF-8"}},
		"image":           {offers: "text/html image/jpeg image/png", want: Content{Image: []byte("PNG")}},
		"image and text":  {offers: "image/jpeg UTF8_STRING", want: Content{Image: []byte("JPEG"), Text: "text as UTF8_STRING"}},
		"files":           {offers: "text/plain text/uri-list image/png", list: `# comment\r\nfile:///a%%20b\r\nfile://host/c%%C3%%BC\r\n`, want: Content{Files: []string{"/a b", "/cü"}}},
		"links":           {offers: "text/uri-list text/plain", list: `https://example.com\r\n`, want: Content{Text: "text as text/plain"}},
		"files and links": {offers: "text/uri-list text/plain", list: `file:///a\nhttps://example.com\n`, want: Content{Text: "text as text/plain"}},
		"other":           {offers: "TIMESTAMP application/x-other"},
	} {
		for _, display := range []string{"WAYLAND_DISPLAY", "DISPLAY"} {
			t.Run(name+" "+display, func(t *testing.T) {
				tools(t, map[string]string{"wl-paste": tool, "xclip": tool})
				t.Setenv(display, "1")
				t.Setenv("OFFERS", test.offers)
				t.Setenv("LIST", test.list)
				if got, err := Read(); err != nil || !reflect.DeepEqual(normal(got), test.want) {
					t.Errorf("Read = %+v, %v; want %+v", got, err, test.want)
				}
			})
		}
	}
}

func normal(c Content) Content {
	if len(c.Image) == 0 {
		c.Image = nil
	}
	return c
}

func TestReadNothing(t *testing.T) {
	calls := tools(t, map[string]string{
		"wl-paste": "echo 'Nothing is copied' >&2; exit 1",
		"xclip":    "echo 'Error: target TARGETS not available' >&2; exit 1",
	})
	t.Setenv("DISPLAY", ":0")
	if content, err := Read(); err != nil || !content.empty() {
		t.Errorf("X11: Read = %+v, %v", content, err)
	}
	calls()
	// What X11 has then is older.
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	if content, err := Read(); err != nil || !content.empty() {
		t.Errorf("Wayland: Read = %+v, %v", content, err)
	}
	if got := calls(); got != "wl-paste --list-types" {
		t.Errorf("calls = %q", got)
	}
}

func TestReadFallsBack(t *testing.T) {
	tools(t, map[string]string{"xsel": "printf text"})
	if _, err := Read(); err != errNoDisplay {
		t.Errorf("without a display: %v", err)
	}
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	t.Setenv("DISPLAY", ":0")
	if content, err := Read(); err != nil || content.Text != "text" {
		t.Errorf("Read = %+v, %v", content, err)
	}

	tools(t, map[string]string{"xclip": "echo \"Error: Can't open\n display\" >&2; exit 1"})
	t.Setenv("DISPLAY", ":0")
	want := "xclip: exit status 1: Error: Can't open display; xsel is not installed"
	if _, err := Read(); err == nil || err.Error() != want {
		t.Errorf("Read = %v, want %s", err, want)
	}
}

func TestToolWithoutAnswer(t *testing.T) {
	tools(t, map[string]string{"wl-paste": "/bin/sleep 60"})
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	start := time.Now()
	if _, err := Read(); err == nil || !strings.Contains(err.Error(), "no answer") {
		t.Errorf("Read = %v", err)
	}
	if elapsed := time.Since(start); elapsed > timeout+3*time.Second {
		t.Errorf("Read took %s", elapsed)
	}
}

// Tools serve the text for as long as it is on the clipboard.
func TestToolStays(t *testing.T) {
	tools(t, map[string]string{"wl-copy": "/bin/cat > /dev/null; /bin/sleep 5 &"})
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	start := time.Now()
	if confirmed, err := Write("text", nil); !confirmed || err != nil {
		t.Errorf("Write = %v, %v", confirmed, err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Write took %s", elapsed)
	}
}

func TestWrite(t *testing.T) {
	const (
		works    = "/bin/cat > /dev/null"
		fails    = "exit 1"
		forwards = `case "$1" in show-options) echo external ;; info) echo 'Ms: (string) x' ;; *) /bin/cat > /dev/null ;; esac`
	)
	osc := "\x1b]52;c;aGVsbG8=\a"
	inTmux := "\x1bPtmux;\x1b" + osc + "\x1b\\"
	for name, test := range map[string]struct {
		environment []string
		scripts     map[string]string
		calls       string // the first word of each
		terminal    string
		confirmed   bool
	}{
		"Wayland":            {environment: []string{"WAYLAND_DISPLAY", "DISPLAY"}, scripts: map[string]string{"wl-copy": works, "xclip": works}, calls: "wl-copy", confirmed: true},
		"X11":                {environment: []string{"WAYLAND_DISPLAY", "DISPLAY"}, scripts: map[string]string{"wl-copy": fails, "xclip": fails, "xsel": works}, calls: "wl-copy xclip xsel", confirmed: true},
		"no display":         {scripts: map[string]string{"xclip": works}, terminal: osc},
		"no tools":           {environment: []string{"DISPLAY"}, terminal: osc},
		"WSL":                {environment: []string{"WSL_DISTRO_NAME"}, scripts: map[string]string{"powershell.exe": works}, calls: "powershell.exe", confirmed: true},
		"WSL with a display": {environment: []string{"WSL_DISTRO_NAME", "DISPLAY"}, scripts: map[string]string{"xclip": works, "powershell.exe": works}, calls: "xclip", confirmed: true},
		"SSH":                {environment: []string{"SSH_TTY", "WSL_DISTRO_NAME"}, scripts: map[string]string{"powershell.exe": works}, terminal: osc},
		"SSH with a display": {environment: []string{"SSH_TTY", "DISPLAY"}, scripts: map[string]string{"xclip": works}, calls: "xclip", terminal: osc, confirmed: true},
		"tmux":               {environment: []string{"TMUX"}, scripts: map[string]string{"tmux": forwards}, calls: "tmux tmux tmux"},
		"tmux with a display": {environment: []string{"TMUX", "DISPLAY"}, scripts: map[string]string{"xclip": works, "tmux": forwards},
			calls: "xclip tmux tmux tmux", confirmed: true},
		"tmux off": {environment: []string{"TMUX"}, scripts: map[string]string{"tmux": "echo off"}, calls: "tmux tmux", terminal: inTmux},
		"tmux without the capability": {environment: []string{"TMUX"}, scripts: map[string]string{"tmux": "echo ' 1: Ms: [missing]'"},
			calls: "tmux tmux", terminal: inTmux},
	} {
		t.Run(name, func(t *testing.T) {
			calls := tools(t, test.scripts)
			for _, name := range test.environment {
				t.Setenv(name, "1")
			}
			var terminal bytes.Buffer
			confirmed, err := Write("hello", &terminal)
			if confirmed != test.confirmed || err != nil {
				t.Errorf("Write = %v, %v; want %v", confirmed, err, test.confirmed)
			}
			var names []string
			for line := range strings.Lines(calls()) {
				names = append(names, strings.Fields(line)[0])
			}
			if got := strings.Join(names, " "); got != test.calls {
				t.Errorf("calls = %q, want %q", got, test.calls)
			}
			if terminal.String() != test.terminal {
				t.Errorf("terminal got %q, want %q", terminal.String(), test.terminal)
			}
		})
	}
}

func TestReadWindowsFromWSL(t *testing.T) {
	tools(t, map[string]string{
		"xclip":          "printf 'image/bmp\\n'", // what WSL makes of a screenshot
		"powershell.exe": `printf '%s\r\n' "$FILES" WsO8cmljaA== UE5H`,
		"wslpath":        `echo "/mnt/c/$2"`,
	})
	t.Setenv("WSL_DISTRO_NAME", "Ubuntu")
	t.Setenv("DISPLAY", ":0")
	want := Content{Text: "Zürich", Image: []byte("PNG")}
	if got, err := Read(); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Read = %+v, %v; want %+v", got, err, want)
	}
	t.Setenv("FILES", "YSBiCmM=")
	want = Content{Files: []string{"/mnt/c/a b", "/mnt/c/c"}}
	if got, err := Read(); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Read = %+v, %v; want %+v", got, err, want)
	}
}
