//go:build darwin && cgo

package input

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -Wno-deprecated-declarations
#cgo LDFLAGS: -framework AppKit -framework Foundation
#import <AppKit/AppKit.h>
#import <Foundation/Foundation.h>
#include <dlfcn.h>
#include <math.h>
#include <stdint.h>

typedef int32_t (*deskpeer_cgs_cursor_seed_fn)(void);

static int deskpeer_cursor_seed(int32_t *outSeed) {
	static deskpeer_cgs_cursor_seed_fn fn = NULL;
	static dispatch_once_t onceToken;
	dispatch_once(&onceToken, ^{
		fn = (deskpeer_cgs_cursor_seed_fn)dlsym(RTLD_DEFAULT, "CGSCurrentCursorSeed");
	});
	if (!fn) {
		return 0;
	}
	if (outSeed) {
		*outSeed = fn();
	}
	return 1;
}

static uint64_t deskpeer_hash_cursor(NSCursor *cursor) {
	if (!cursor) {
		return 0;
	}
	NSImage *img = [cursor image];
	if (!img) {
		return 0;
	}
	NSData *tiff = [img TIFFRepresentation];
	if (!tiff || tiff.length == 0) {
		return 0;
	}
	const uint8_t *bytes = (const uint8_t *)tiff.bytes;
	size_t len = tiff.length;
	uint64_t h = 14695981039346656037ULL;
	for (size_t i = 0; i < len; i++) {
		h ^= (uint64_t)bytes[i];
		h *= 1099511628211ULL;
	}
	NSPoint hs = [cursor hotSpot];
	int32_t hx = (int32_t)llround(hs.x);
	int32_t hy = (int32_t)llround(hs.y);
	h ^= (uint64_t)(uint32_t)hx;
	h *= 1099511628211ULL;
	h ^= (uint64_t)(uint32_t)hy;
	h *= 1099511628211ULL;
	return h;
}

enum {
	DP_CUR_UNKNOWN      = 0,
	DP_CUR_DEFAULT      = 1,
	DP_CUR_TEXT         = 2,
	DP_CUR_POINTER      = 3,
	DP_CUR_CROSSHAIR    = 4,
	DP_CUR_RESIZE_EW    = 5,
	DP_CUR_RESIZE_NS    = 6,
	DP_CUR_NOT_ALLOWED  = 7,
	DP_CUR_MOVE         = 8
};

typedef struct {
	uint64_t hash;
	int shape;
} DeskPeerDarwinCursorEntry;

static const DeskPeerDarwinCursorEntry *deskpeer_darwin_std_cursors(size_t *outCount) {
	static DeskPeerDarwinCursorEntry table[16];
	static size_t count = 0;
	static dispatch_once_t onceToken;
	dispatch_once(&onceToken, ^{
		@autoreleasepool {
			struct {
				NSCursor *cursor;
				int shape;
			} candidates[] = {
				{[NSCursor arrowCursor], DP_CUR_DEFAULT},
				{[NSCursor IBeamCursor], DP_CUR_TEXT},
				{[NSCursor IBeamCursorForVerticalLayout], DP_CUR_TEXT},
				{[NSCursor pointingHandCursor], DP_CUR_POINTER},
				{[NSCursor crosshairCursor], DP_CUR_CROSSHAIR},
				{[NSCursor resizeLeftRightCursor], DP_CUR_RESIZE_EW},
				{[NSCursor resizeLeftCursor], DP_CUR_RESIZE_EW},
				{[NSCursor resizeRightCursor], DP_CUR_RESIZE_EW},
				{[NSCursor resizeUpDownCursor], DP_CUR_RESIZE_NS},
				{[NSCursor resizeUpCursor], DP_CUR_RESIZE_NS},
				{[NSCursor resizeDownCursor], DP_CUR_RESIZE_NS},
				{[NSCursor operationNotAllowedCursor], DP_CUR_NOT_ALLOWED},
				{[NSCursor openHandCursor], DP_CUR_MOVE},
				{[NSCursor closedHandCursor], DP_CUR_MOVE},
			};
			size_t n = sizeof(candidates) / sizeof(candidates[0]);
			for (size_t i = 0; i < n && count < 16; i++) {
				uint64_t h = deskpeer_hash_cursor(candidates[i].cursor);
				if (h != 0) {
					table[count].hash = h;
					table[count].shape = candidates[i].shape;
					count++;
				}
			}
		}
	});
	if (outCount) {
		*outCount = count;
	}
	return table;
}

static int deskpeer_darwin_cursor_supported(void) {
	@autoreleasepool {
		NSCursor *cur = [NSCursor currentSystemCursor];
		return (cur != nil && [cur image] != nil) ? 1 : 0;
	}
}

static int deskpeer_darwin_current_cursor_shape(int *outShape) {
	static int hasCachedSeed = 0;
	static int32_t cachedSeed = 0;
	static int cachedShape = DP_CUR_DEFAULT;

	int32_t seed = 0;
	int hasSeed = deskpeer_cursor_seed(&seed);
	if (hasSeed && hasCachedSeed && seed == cachedSeed) {
		if (outShape) *outShape = cachedShape;
		return 1;
	}

	@autoreleasepool {
		NSCursor *cur = [NSCursor currentSystemCursor];
		if (!cur) {
			return 0;
		}
		uint64_t h = deskpeer_hash_cursor(cur);
		int matched = DP_CUR_DEFAULT;
		if (h != 0) {
			size_t count = 0;
			const DeskPeerDarwinCursorEntry *table = deskpeer_darwin_std_cursors(&count);
			for (size_t i = 0; i < count; i++) {
				if (table[i].hash == h) {
					matched = table[i].shape;
					break;
				}
			}
		}
		if (hasSeed) {
			cachedSeed = seed;
			hasCachedSeed = 1;
		}
		cachedShape = matched;
		if (outShape) *outShape = matched;
		return 1;
	}
}
*/
import "C"

import "sync"

var (
	darwinCursorSuppOnce sync.Once
	darwinCursorSupp     bool
	darwinCursorMu       sync.Mutex
)

// CurrentCursorShapeSupported probes once at runtime whether macOS exposes the
// system cursor for low-latency local hardware cursor rendering.
func CurrentCursorShapeSupported() bool {
	darwinCursorSuppOnce.Do(func() {
		darwinCursorSupp = C.deskpeer_darwin_cursor_supported() != 0
	})
	return darwinCursorSupp
}

// CurrentCursorShape returns the current macOS system cursor token using an
// O(1) cursor-seed fast path when the cursor has not changed.
func CurrentCursorShape() (string, bool) {
	if !CurrentCursorShapeSupported() {
		return "", false
	}
	darwinCursorMu.Lock()
	var code C.int
	ok := C.deskpeer_darwin_current_cursor_shape(&code) != 0
	darwinCursorMu.Unlock()
	if !ok {
		return "", false
	}
	switch int(code) {
	case C.DP_CUR_TEXT:
		return CursorText, true
	case C.DP_CUR_POINTER:
		return CursorPointer, true
	case C.DP_CUR_CROSSHAIR:
		return CursorCrosshair, true
	case C.DP_CUR_RESIZE_EW:
		return CursorResizeEW, true
	case C.DP_CUR_RESIZE_NS:
		return CursorResizeNS, true
	case C.DP_CUR_NOT_ALLOWED:
		return CursorNotAllowed, true
	case C.DP_CUR_MOVE:
		return CursorMove, true
	default:
		return CursorDefault, true
	}
}
