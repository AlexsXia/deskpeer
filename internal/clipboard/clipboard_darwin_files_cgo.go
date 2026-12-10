//go:build darwin && cgo

package clipboard

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework Foundation
#import <AppKit/AppKit.h>
#import <Foundation/Foundation.h>
#include <stdlib.h>
#include <string.h>

static int deskpeerPasteboardHasPNG(void) {
	@autoreleasepool {
		NSPasteboard *pb = [NSPasteboard generalPasteboard];
		if (!pb) return 0;
		NSString *avail = [pb availableTypeFromArray:@[NSPasteboardTypePNG, @"public.png"]];
		return avail != nil ? 1 : 0;
	}
}

static int deskpeerPasteboardReadFiles(char **outBuf, size_t *outLen) {
	if (!outBuf || !outLen) return -1;
	*outBuf = NULL;
	*outLen = 0;
	@autoreleasepool {
		NSPasteboard *pb = [NSPasteboard generalPasteboard];
		if (!pb) return -2;
		NSDictionary *opts = @{NSPasteboardURLReadingFileURLsOnlyKey: @YES};
		NSArray *urls = [pb readObjectsForClasses:@[[NSURL class]] options:opts];
		if (!urls || urls.count == 0) {
			return 0;
		}
		NSMutableData *buf = [NSMutableData data];
		for (id obj in urls) {
			if (![obj isKindOfClass:[NSURL class]]) continue;
			NSURL *u = (NSURL *)obj;
			if (![u isFileURL]) continue;
			NSString *path = [u path];
			if (!path || path.length == 0) continue;
			const char *utf8 = [path UTF8String];
			if (!utf8 || utf8[0] == '\0') continue;
			[buf appendBytes:utf8 length:strlen(utf8) + 1];
		}
		if (buf.length == 0) {
			return 0;
		}
		char *copy = (char *)malloc(buf.length);
		if (!copy) return -3;
		memcpy(copy, buf.bytes, buf.length);
		*outBuf = copy;
		*outLen = buf.length;
		return 1;
	}
}

static int deskpeerPasteboardWriteFiles(const char *nulSepPaths, size_t totalLen) {
	if (!nulSepPaths || totalLen == 0) return -1;
	@autoreleasepool {
		NSMutableArray<NSURL *> *urls = [NSMutableArray array];
		size_t pos = 0;
		while (pos < totalLen) {
			size_t end = pos;
			while (end < totalLen && nulSepPaths[end] != '\0') {
				end++;
			}
			if (end > pos) {
				NSString *path = [[NSString alloc] initWithBytes:nulSepPaths + pos length:(end - pos) encoding:NSUTF8StringEncoding];
				if (path && path.length > 0) {
					NSURL *u = [NSURL fileURLWithPath:path];
					if (u) {
						[urls addObject:u];
					}
				}
			}
			pos = end + 1;
		}
		if (urls.count == 0) return -2;
		NSPasteboard *pb = [NSPasteboard generalPasteboard];
		if (!pb) return -3;
		[pb clearContents];
		BOOL ok = [pb writeObjects:urls];
		return ok ? 0 : -4;
	}
}
*/
import "C"

import (
	"bytes"
	"errors"
	"fmt"
	"unsafe"
)

func darwinHasPNG() bool {
	return C.deskpeerPasteboardHasPNG() != 0
}

func readDarwinFilePaths() ([]string, error) {
	var buf *C.char
	var n C.size_t
	rc := C.deskpeerPasteboardReadFiles(&buf, &n)
	if buf != nil {
		defer C.free(unsafe.Pointer(buf))
	}
	if rc < 0 {
		return nil, fmt.Errorf("read macOS pasteboard files failed (%d)", int(rc))
	}
	if rc == 0 || buf == nil || n == 0 {
		return nil, nil
	}
	raw := C.GoBytes(unsafe.Pointer(buf), C.int(n))
	parts := bytes.Split(raw, []byte{0})
	paths := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) == 0 {
			continue
		}
		paths = append(paths, string(p))
	}
	return paths, nil
}

func writeDarwinFilePaths(paths []string) error {
	if len(paths) == 0 {
		return errors.New("clipboard file list is empty")
	}
	var buf bytes.Buffer
	for _, p := range paths {
		buf.WriteString(p)
		buf.WriteByte(0)
	}
	raw := buf.Bytes()
	rc := C.deskpeerPasteboardWriteFiles((*C.char)(unsafe.Pointer(&raw[0])), C.size_t(len(raw)))
	if rc != 0 {
		return fmt.Errorf("write macOS pasteboard files failed (%d)", int(rc))
	}
	return nil
}
