//go:build darwin && !cgo

package clipboard

import (
	"encoding/json"
	"errors"
	"fmt"
)

func darwinHasPNG() bool {
	info, err := runDarwinOutput("osascript", "-e", "clipboard info")
	return err == nil && clipboardInfoHasPNG(string(info))
}

func readDarwinFilePaths() ([]string, error) {
	script := `
ObjC.import('AppKit');
ObjC.import('Foundation');
var pb = $.NSPasteboard.generalPasteboard;
var opts = $.NSDictionary.dictionaryWithObjectForKey($(true), $.NSPasteboardURLReadingFileURLsOnlyKey);
var urls = pb.readObjectsForClassesOptions($.NSArray.arrayWithObject($.NSURL), opts);
var out = [];
if (urls) {
  for (var i = 0; i < urls.count; i++) {
    var u = urls.objectAtIndex(i);
    if (u.isFileURL) {
      var p = ObjC.unwrap(u.path);
      if (p) out.push(p);
    }
  }
}
JSON.stringify(out);
`
	raw, err := runDarwinOutput("osascript", "-l", "JavaScript", "-e", script)
	if err != nil {
		return nil, err
	}
	var paths []string
	if err := json.Unmarshal(raw, &paths); err != nil {
		return nil, err
	}
	return paths, nil
}

func writeDarwinFilePaths(paths []string) error {
	if len(paths) == 0 {
		return errors.New("clipboard file list is empty")
	}
	encoded, err := json.Marshal(paths)
	if err != nil {
		return err
	}
	script := fmt.Sprintf(`
ObjC.import('AppKit');
ObjC.import('Foundation');
var paths = %s;
var urls = $.NSMutableArray.alloc.init;
for (var i = 0; i < paths.length; i++) {
  urls.addObject($.NSURL.fileURLWithPath($(paths[i])));
}
var pb = $.NSPasteboard.generalPasteboard;
pb.clearContents;
if (!pb.writeObjects(urls)) {
  throw new Error('writeObjects failed');
}
`, string(encoded))
	_, err = runDarwinOutput("osascript", "-l", "JavaScript", "-e", script)
	return err
}
