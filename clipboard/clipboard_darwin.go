package clipboard

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

func forwardedDisplay() bool { return false }

// Other programs copy images as TIFF. A copied file also brings its icon.
const readScript = `
ObjC.import("AppKit");
const board = $.NSPasteboard.generalPasteboard;
const content = {};
const files = [];
const urls = board.readObjectsForClassesOptions($.NSArray.arrayWithObject($.NSURL.class), $());
for (let i = 0; !urls.isNil() && i < urls.count; i++) {
	const url = urls.objectAtIndex(i);
	if (url.isFileURL) files.push(url.path.js);
}
if (files.length > 0) {
	content.Files = files;
} else {
	const text = board.stringForType("public.utf8-plain-text");
	if (!text.isNil()) content.Text = text.js;
	let image = board.dataForType("public.png");
	if (image.isNil()) {
		const tiff = board.dataForType("public.tiff");
		const bitmap = tiff.isNil() ? tiff : $.NSBitmapImageRep.imageRepWithData(tiff);
		if (!bitmap.isNil()) image = bitmap.representationUsingTypeProperties($.NSBitmapImageFileTypePNG, $.NSDictionary.dictionary);
	}
	if (!image.isNil()) content.Image = image.base64EncodedStringWithOptions(0).js;
}
JSON.stringify(content);
`

func read() (Content, error) {
	var content Content
	out, err := output("osascript", "-l", "JavaScript", "-e", readScript)
	if err != nil {
		return content, err
	}
	if err := json.Unmarshal(out, &content); err != nil {
		return Content{}, fmt.Errorf("osascript: %w", err)
	}
	return content, nil
}

func write(text string) error {
	return run(func(cmd *exec.Cmd) {
		cmd.Stdin = strings.NewReader(text)
		// Otherwise pbcopy takes the encoding from the locale, which a
		// program does not always have.
		cmd.Env = append(cmd.Environ(), "LC_ALL=en_US.UTF-8")
	}, "pbcopy")
}
