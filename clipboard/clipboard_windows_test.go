package clipboard

import (
	"os"
	"testing"
)

// WSL goes through PowerShell for what Windows does itself here.
func TestSystemPowerShell(t *testing.T) {
	if os.Getenv("TEST_CLIPBOARD") == "" {
		t.Skip("set TEST_CLIPBOARD=1 to use the clipboard of this system")
	}
	const text = "Zürich 世界 👩‍💻\n\n\t\"two\"  \n"
	if err := writePowerShell(text); err != nil {
		t.Fatal(err)
	}
	for name, read := range map[string]func() (Content, error){"Windows": read, "PowerShell": readPowerShell} {
		if content, err := read(); err != nil || content.Text != text || content.Files != nil || len(content.Image) != 0 {
			t.Errorf("%s = %+v, %v", name, content, err)
		}
	}

	var files []string
	for _, name := range []string{"a ü.txt", "b.txt"} {
		files = append(files, t.TempDir()+`\`+name)
		if err := os.WriteFile(files[len(files)-1], nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("OTHER", files[1])
	copyWith(t, "both files", files[0])
	for name, read := range map[string]func() (Content, error){"Windows": read, "PowerShell": readPowerShell} {
		if content, err := read(); err != nil || len(content.Files) != 2 || content.Files[0] != files[0] || content.Files[1] != files[1] || content.Text != "" {
			t.Errorf("%s = %+v, %v; want %q", name, content, err, files)
		}
	}
}
