//go:build !darwin

package clipboard

import (
	"encoding/base64"
	"fmt"
	"strings"
)

// Lines of Base64 get through any encoding of the console: the paths of
// copied files, the text and the image.
const powerShellRead = `$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$clipboard = [System.Windows.Forms.Clipboard]
$files = @($clipboard::GetFileDropList()) -join [char]10
$text = $clipboard::GetText()
$png = New-Object System.IO.MemoryStream
if (-not $files) {
	$image = $clipboard::GetImage()
	if ($image) { $image.Save($png, [System.Drawing.Imaging.ImageFormat]::Png) }
}
[Console]::WriteLine([Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($files)))
[Console]::WriteLine([Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($text)))
[Console]::WriteLine([Convert]::ToBase64String($png.ToArray()))`

const powerShellWrite = `$ErrorActionPreference = 'Stop'
[Console]::InputEncoding = [Text.Encoding]::UTF8
Set-Clipboard -Value ([Console]::In.ReadToEnd())`

func powerShellArgs(script string) []string {
	return []string{"-NoProfile", "-NoLogo", "-NonInteractive", "-Sta", "-Command", script}
}

func readPowerShell() (Content, error) {
	out, err := output(powerShell, powerShellArgs(powerShellRead)...)
	if err != nil {
		return Content{}, err
	}
	var parts [3][]byte
	lines := strings.Split(string(out), "\n")
	if len(lines) < len(parts) {
		return Content{}, fmt.Errorf("%s: incomplete answer", powerShell)
	}
	for i := range parts {
		if parts[i], err = base64.StdEncoding.DecodeString(strings.TrimSpace(lines[i])); err != nil {
			return Content{}, fmt.Errorf("%s: %w", powerShell, err)
		}
	}
	if len(parts[0]) == 0 {
		return Content{Text: string(parts[1]), Image: parts[2]}, nil
	}
	var content Content
	for path := range strings.SplitSeq(string(parts[0]), "\n") {
		content.Files = append(content.Files, localPath(path))
	}
	return content, nil
}

func writePowerShell(text string) error {
	return input(text, powerShell, powerShellArgs(powerShellWrite)...)
}
