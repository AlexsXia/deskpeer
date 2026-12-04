//go:build darwin && cgo

package capture

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework CoreGraphics -framework CoreFoundation -framework Foundation -framework ScreenCaptureKit
#include <Availability.h>
#include <CoreGraphics/CoreGraphics.h>
#include <CoreFoundation/CoreFoundation.h>
#import <Foundation/Foundation.h>
#import <ScreenCaptureKit/ScreenCaptureKit.h>
#include <dispatch/dispatch.h>
#include <stdlib.h>
#include <string.h>

@interface DeskPeerCaptureState : NSObject
@property (nonatomic, assign) BOOL cancelled;
@property (nonatomic, assign) BOOL unsupportedOS;
@property (nonatomic, assign) CGImageRef image;
@property (nonatomic, copy) NSString *errorMessage;
@end

@implementation DeskPeerCaptureState
- (void)dealloc {
	if (_image != NULL) {
		CGImageRelease(_image);
		_image = NULL;
	}
}
@end

static CGDirectDisplayID deskpeer_display_id(int displayIndex) {
	CGDirectDisplayID mainID = CGMainDisplayID();
	if (displayIndex == 0) {
		return mainID;
	}
	uint32_t count = 0;
	if (CGGetActiveDisplayList(0, NULL, &count) != kCGErrorSuccess || count == 0) {
		return 0;
	}
	CGDirectDisplayID *ids = (CGDirectDisplayID *)calloc((size_t)count, sizeof(CGDirectDisplayID));
	if (ids == NULL) {
		return 0;
	}
	CGDirectDisplayID found = 0;
	if (CGGetActiveDisplayList(count, ids, &count) == kCGErrorSuccess) {
		int index = 0;
		for (uint32_t i = 0; i < count; i++) {
			if (ids[i] == mainID) {
				continue;
			}
			index++;
			if (index == displayIndex) {
				found = ids[i];
				break;
			}
		}
	}
	free(ids);
	return found;
}

static void deskpeer_display_pixel_size(int displayIndex, int *outW, int *outH) {
	if (outW != NULL) {
		*outW = 0;
	}
	if (outH != NULL) {
		*outH = 0;
	}
	CGDirectDisplayID targetID = deskpeer_display_id(displayIndex);
	if (targetID == 0) {
		return;
	}
	CGDisplayModeRef mode = CGDisplayCopyDisplayMode(targetID);
	if (mode == NULL) {
		return;
	}
	if (outW != NULL) {
		*outW = (int)CGDisplayModeGetPixelWidth(mode);
	}
	if (outH != NULL) {
		*outH = (int)CGDisplayModeGetPixelHeight(mode);
	}
	CGDisplayModeRelease(mode);
}

static int deskpeer_avfoundation_screen_index(int displayIndex) {
	CGDirectDisplayID targetID = deskpeer_display_id(displayIndex);
	if (targetID == 0) {
		return displayIndex;
	}
	uint32_t count = 0;
	if (CGGetActiveDisplayList(0, NULL, &count) != kCGErrorSuccess || count == 0) {
		return displayIndex;
	}
	CGDirectDisplayID *ids = (CGDirectDisplayID *)calloc((size_t)count, sizeof(CGDirectDisplayID));
	if (ids == NULL) {
		return displayIndex;
	}
	int found = displayIndex;
	if (CGGetActiveDisplayList(count, ids, &count) == kCGErrorSuccess) {
		for (uint32_t i = 0; i < count; i++) {
			if (ids[i] == targetID) {
				found = (int)i;
				break;
			}
		}
	}
	free(ids);
	return found;
}

static char *deskpeer_strdup_nsstring(NSString *str) {
	if (str == nil) {
		return NULL;
	}
	const char *utf8 = [str UTF8String];
	if (utf8 == NULL) {
		return NULL;
	}
	return strdup(utf8);
}

static int deskpeer_capture_display(int displayIndex, int widthHint, int heightHint, int timeoutMs, unsigned char **rgbaOut, int *outWidth, int *outHeight, char **errOut) {
	if (rgbaOut != NULL) {
		*rgbaOut = NULL;
	}
	if (outWidth != NULL) {
		*outWidth = 0;
	}
	if (outHeight != NULL) {
		*outHeight = 0;
	}
	if (errOut != NULL) {
		*errOut = NULL;
	}

	@autoreleasepool {
		CGDirectDisplayID targetID = deskpeer_display_id(displayIndex);
		if (targetID == 0) {
			if (errOut != NULL) {
				*errOut = strdup("ScreenCaptureKit: display is not available");
			}
			return -1;
		}
		if (timeoutMs <= 0) {
			timeoutMs = 5000;
		}

		DeskPeerCaptureState *state = [[DeskPeerCaptureState alloc] init];
		dispatch_semaphore_t sem = dispatch_semaphore_create(0);

		[SCShareableContent getShareableContentWithCompletionHandler:^(SCShareableContent *content, NSError *error) {
			@autoreleasepool {
				@synchronized(state) {
					if (state.cancelled) {
						return;
					}
					if (error != nil || content == nil) {
						NSString *desc = error != nil ? [error localizedDescription] : @"no shareable content";
						state.errorMessage = [NSString stringWithFormat:@"ScreenCaptureKit: %@", desc];
						dispatch_semaphore_signal(sem);
						return;
					}
				}

				if (@available(macOS 14.0, *)) {
					SCDisplay *targetDisplay = nil;
					for (SCDisplay *display in content.displays) {
						if (display.displayID == targetID) {
							targetDisplay = display;
							break;
						}
					}
					if (targetDisplay == nil) {
						@synchronized(state) {
							if (!state.cancelled) {
								state.errorMessage = @"ScreenCaptureKit: display not found";
								dispatch_semaphore_signal(sem);
							}
						}
						return;
					}

					SCContentFilter *filter = [[SCContentFilter alloc] initWithDisplay:targetDisplay excludingWindows:@[]];
					SCStreamConfiguration *config = [[SCStreamConfiguration alloc] init];
					NSInteger width = targetDisplay.width > 0 ? targetDisplay.width : widthHint;
					NSInteger height = targetDisplay.height > 0 ? targetDisplay.height : heightHint;
					if (width > 0) {
						config.width = (size_t)width;
					}
					if (height > 0) {
						config.height = (size_t)height;
					}
					config.showsCursor = YES;

					[SCScreenshotManager captureImageWithFilter:filter
					                              configuration:config
					                          completionHandler:^(CGImageRef img, NSError *imgErr) {
						@autoreleasepool {
							@synchronized(state) {
								if (state.cancelled) {
									return;
								}
								if (imgErr != nil || img == NULL) {
									NSString *desc = imgErr != nil ? [imgErr localizedDescription] : @"empty image";
									state.errorMessage = [NSString stringWithFormat:@"ScreenCaptureKit: %@", desc];
								} else {
									state.image = CGImageRetain(img);
								}
								dispatch_semaphore_signal(sem);
							}
						}
					}];
					return;
				}

				@synchronized(state) {
					if (!state.cancelled) {
						state.unsupportedOS = YES;
						dispatch_semaphore_signal(sem);
					}
				}
			}
		}];

		dispatch_time_t deadline = dispatch_time(DISPATCH_TIME_NOW, (int64_t)timeoutMs * NSEC_PER_MSEC);
		long timedOut = dispatch_semaphore_wait(sem, deadline);
		if (timedOut != 0) {
			@synchronized(state) {
				state.cancelled = YES;
			}
			if (errOut != NULL) {
				*errOut = strdup("ScreenCaptureKit: capture timed out");
			}
			return -1;
		}

		CGImageRef captured = NULL;
		BOOL unsupportedOS = NO;
		NSString *errorMessage = nil;
		@synchronized(state) {
			unsupportedOS = state.unsupportedOS;
			errorMessage = state.errorMessage;
			if (state.image != NULL) {
				captured = CGImageRetain(state.image);
			}
		}

		if (unsupportedOS) {
			if (captured != NULL) {
				CGImageRelease(captured);
			}
			return 1;
		}
		if (errorMessage != nil || captured == NULL) {
			if (captured != NULL) {
				CGImageRelease(captured);
			}
			if (errOut != NULL) {
				*errOut = deskpeer_strdup_nsstring(errorMessage != nil ? errorMessage : @"ScreenCaptureKit: capture failed");
			}
			return -1;
		}

		size_t w = CGImageGetWidth(captured);
		size_t h = CGImageGetHeight(captured);
		if (w == 0 || h == 0 || w > 16384 || h > 16384) {
			CGImageRelease(captured);
			if (errOut != NULL) {
				*errOut = strdup("ScreenCaptureKit: invalid captured image dimensions");
			}
			return -1;
		}

		size_t stride = w * 4;
		unsigned char *buf = (unsigned char *)calloc(h, stride);
		if (buf == NULL) {
			CGImageRelease(captured);
			if (errOut != NULL) {
				*errOut = strdup("ScreenCaptureKit: out of memory");
			}
			return -1;
		}

		CGColorSpaceRef cs = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
		if (cs == NULL) {
			free(buf);
			CGImageRelease(captured);
			if (errOut != NULL) {
				*errOut = strdup("ScreenCaptureKit: cannot create color space");
			}
			return -1;
		}
		CGContextRef bitmap = CGBitmapContextCreate(
			buf,
			w,
			h,
			8,
			stride,
			cs,
			(CGBitmapInfo)kCGImageAlphaNoneSkipLast | (CGBitmapInfo)kCGBitmapByteOrder32Big
		);
		CGColorSpaceRelease(cs);
		if (bitmap == NULL) {
			free(buf);
			CGImageRelease(captured);
			if (errOut != NULL) {
				*errOut = strdup("ScreenCaptureKit: cannot create bitmap context");
			}
			return -1;
		}
		CGContextDrawImage(bitmap, CGRectMake(0, 0, (CGFloat)w, (CGFloat)h), captured);
		CGContextRelease(bitmap);
		CGImageRelease(captured);

		if (rgbaOut != NULL) {
			*rgbaOut = buf;
		} else {
			free(buf);
		}
		if (outWidth != NULL) {
			*outWidth = (int)w;
		}
		if (outHeight != NULL) {
			*outHeight = (int)h;
		}
		return 0;
	}
}
*/
import "C"

import (
	"context"
	"errors"
	"image"
	"time"
	"unsafe"
)

// AVFoundationScreenIndex maps a logical DeskPeer display index to FFmpeg
// avfoundation's "Capture screen N" index, which follows CGGetActiveDisplayList
// order rather than putting CGMainDisplayID first.
func AVFoundationScreenIndex(displayIndex int) int {
	if displayIndex < 0 {
		return 0
	}
	idx := int(C.deskpeer_avfoundation_screen_index(C.int(displayIndex)))
	if idx < 0 {
		return 0
	}
	return idx
}

func displayPixelSize(displayIndex int) (int, int) {
	if displayIndex < 0 {
		return 0, 0
	}
	var w, h C.int
	C.deskpeer_display_pixel_size(C.int(displayIndex), &w, &h)
	return int(w), int(h)
}

func capturePlatformDisplay(ctx context.Context, monitor Monitor) (image.Image, bool, error) {
	timeoutMs := 5000
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil, true, ctx.Err()
		}
		ms := int(remaining.Milliseconds())
		if ms < 100 {
			ms = 100
		}
		if ms < timeoutMs {
			timeoutMs = ms
		}
	}

	var rgbaPtr *C.uchar
	var width C.int
	var height C.int
	var errPtr *C.char
	rc := C.deskpeer_capture_display(
		C.int(monitor.ID),
		C.int(monitor.CaptureWidth()),
		C.int(monitor.CaptureHeight()),
		C.int(timeoutMs),
		&rgbaPtr,
		&width,
		&height,
		&errPtr,
	)
	if errPtr != nil {
		defer C.free(unsafe.Pointer(errPtr))
	}
	if rgbaPtr != nil {
		defer C.free(unsafe.Pointer(rgbaPtr))
	}

	if rc == 1 {
		// macOS 13: SCShareableContent succeeded (Screen Recording authorized);
		// fall back to legacy CoreGraphics rectangle capture.
		return nil, false, nil
	}
	if rc != 0 {
		msg := "ScreenCaptureKit: capture failed"
		if errPtr != nil {
			msg = C.GoString(errPtr)
		}
		return nil, true, errors.New(msg)
	}

	w := int(width)
	h := int(height)
	size := w * h * 4
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	raw := unsafe.Slice((*byte)(unsafe.Pointer(rgbaPtr)), size)
	copy(img.Pix, raw)
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 0xff
	}
	return img, true, nil
}
