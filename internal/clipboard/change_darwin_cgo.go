//go:build darwin && cgo

package clipboard

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#include <stdint.h>
#import <AppKit/AppKit.h>

static uint64_t deskpeerPasteboardChangeCount(void) {
	@autoreleasepool {
		return (uint64_t)[[NSPasteboard generalPasteboard] changeCount];
	}
}
*/
import "C"

func (darwinBackend) ChangeCount() (uint64, bool) {
	return uint64(C.deskpeerPasteboardChangeCount()), true
}
