//go:build darwin && cgo

package capture

/*
#cgo LDFLAGS: -framework CoreGraphics -framework CoreFoundation
#include <CoreGraphics/CoreGraphics.h>
#include <CoreFoundation/CoreFoundation.h>

static void deskpeer_display_panel_info(double x, double y, int *logicalW, int *logicalH, int *backingW, int *backingH, int *nativeW, int *nativeH) {
	if (logicalW) *logicalW = 0;
	if (logicalH) *logicalH = 0;
	if (backingW) *backingW = 0;
	if (backingH) *backingH = 0;
	if (nativeW) *nativeW = 0;
	if (nativeH) *nativeH = 0;

	CGDirectDisplayID displayID = 0;
	uint32_t matchCount = 0;
	CGPoint pt = CGPointMake(x, y);
	if (CGGetDisplaysWithPoint(pt, 1, &displayID, &matchCount) != kCGErrorSuccess || matchCount == 0 || displayID == 0) {
		displayID = CGMainDisplayID();
	}
	if (displayID == 0) {
		return;
	}

	CGDisplayModeRef cur = CGDisplayCopyDisplayMode(displayID);
	if (cur != NULL) {
		if (logicalW) *logicalW = (int)CGDisplayModeGetWidth(cur);
		if (logicalH) *logicalH = (int)CGDisplayModeGetHeight(cur);
		if (backingW) *backingW = (int)CGDisplayModeGetPixelWidth(cur);
		if (backingH) *backingH = (int)CGDisplayModeGetPixelHeight(cur);
		CGDisplayModeRelease(cur);
	}

	// kDisplayModeNativeFlag (IOKit/graphics/IOGraphicsTypes.h) is 0x02000000.
	const uint32_t kNativeFlag = 0x02000000u;
	CFArrayRef modes = CGDisplayCopyAllDisplayModes(displayID, NULL);
	if (modes != NULL) {
		CFIndex n = CFArrayGetCount(modes);
		int bestW = 0;
		int bestH = 0;
		for (CFIndex i = 0; i < n; i++) {
			CGDisplayModeRef m = (CGDisplayModeRef)CFArrayGetValueAtIndex(modes, i);
			if (m == NULL) continue;
			uint32_t flags = CGDisplayModeGetIOFlags(m);
			if ((flags & kNativeFlag) == 0) continue;
			int pw = (int)CGDisplayModeGetPixelWidth(m);
			int ph = (int)CGDisplayModeGetPixelHeight(m);
			if ((long long)pw * (long long)ph > (long long)bestW * (long long)bestH) {
				bestW = pw;
				bestH = ph;
			}
		}
		if (nativeW) *nativeW = bestW;
		if (nativeH) *nativeH = bestH;
		CFRelease(modes);
	}
}
*/
import "C"

func displayPanelInfoAtPoint(x, y float64) DisplayPanelInfo {
	var lw, lh, bw, bh, nw, nh C.int
	C.deskpeer_display_panel_info(C.double(x), C.double(y), &lw, &lh, &bw, &bh, &nw, &nh)
	return DisplayPanelInfo{
		LogicalW: int(lw),
		LogicalH: int(lh),
		BackingW: int(bw),
		BackingH: int(bh),
		NativeW:  int(nw),
		NativeH:  int(nh),
	}
}
