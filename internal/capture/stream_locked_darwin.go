//go:build darwin && cgo

package capture

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework CoreGraphics -framework CoreFoundation
#include <CoreGraphics/CoreGraphics.h>
#include <CoreFoundation/CoreFoundation.h>
#include <dlfcn.h>
#include <stdlib.h>

typedef CGImageRef (*deskpeer_locked_cg_image_fn)(CGDirectDisplayID);

static CGDirectDisplayID deskpeer_locked_display_id(int displayIndex) {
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

static int deskpeer_locked_capture_frame(int displayIndex, int width, int height, unsigned char *out, size_t outCap) {
	if (out == NULL || width <= 1 || height <= 1) {
		return 0;
	}
	size_t stride = (size_t)width * 4;
	size_t need = stride * (size_t)height;
	if (outCap < need) {
		return 0;
	}
	CGDirectDisplayID displayID = deskpeer_locked_display_id(displayIndex);
	if (displayID == 0) {
		return 0;
	}
	deskpeer_locked_cg_image_fn createImage = (deskpeer_locked_cg_image_fn)dlsym(RTLD_DEFAULT, "CGDisplayCreateImage");
	if (createImage == NULL) {
		return 0;
	}
	CGImageRef image = createImage(displayID);
	if (image == NULL) {
		return 0;
	}
	CGColorSpaceRef colorSpace = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
	if (colorSpace == NULL) {
		CGImageRelease(image);
		return 0;
	}
	CGContextRef context = CGBitmapContextCreate(
		out,
		(size_t)width,
		(size_t)height,
		8,
		stride,
		colorSpace,
		(CGBitmapInfo)kCGImageAlphaNoneSkipFirst | (CGBitmapInfo)kCGBitmapByteOrder32Little
	);
	CGColorSpaceRelease(colorSpace);
	if (context == NULL) {
		CGImageRelease(image);
		return 0;
	}
	CGContextSetInterpolationQuality(context, kCGInterpolationMedium);
	CGContextSetRGBFillColor(context, 0, 0, 0, 1);
	CGContextFillRect(context, CGRectMake(0, 0, (CGFloat)width, (CGFloat)height));
	CGFloat imageWidth = (CGFloat)CGImageGetWidth(image);
	CGFloat imageHeight = (CGFloat)CGImageGetHeight(image);
	CGRect destination = CGRectMake(0, 0, (CGFloat)width, (CGFloat)height);
	if (imageWidth > 0 && imageHeight > 0) {
		CGFloat sx = (CGFloat)width / imageWidth;
		CGFloat sy = (CGFloat)height / imageHeight;
		CGFloat scale = sx < sy ? sx : sy;
		CGFloat drawWidth = imageWidth * scale;
		CGFloat drawHeight = imageHeight * scale;
		destination = CGRectMake(
			((CGFloat)width - drawWidth) * 0.5,
			((CGFloat)height - drawHeight) * 0.5,
			drawWidth,
			drawHeight
		);
	}
	CGContextDrawImage(context, destination, image);
	CGContextRelease(context);
	CGImageRelease(image);
	return 1;
}
*/
import "C"

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

// LockedDisplayStream captures the current lock screen through the legacy
// CGDisplayCreateImage API. ScreenCaptureKit invalidates its stream on lock in
// some macOS session states, while the legacy path still returns real pixels.
type LockedDisplayStream struct {
	Width  int
	Height int

	displayIndex int
	frameSize    int
	interval     time.Duration
	mu           sync.Mutex
	next         time.Time
	pending      []byte
	closed       atomic.Bool
}

// StartLockedDisplayStream probes and prepares a lock-screen frame source.
func StartLockedDisplayStream(ctx context.Context, displayIndex, width, height, fps int) (*LockedDisplayStream, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if !ScreenLocked() {
		return nil, errors.New("macOS screen is not locked")
	}
	w := (max(width, 2) + 1) &^ 1
	h := (max(height, 2) + 1) &^ 1
	if fps <= 0 {
		fps = 15
	}
	frameSize := w * h * 4
	probe := make([]byte, frameSize)
	if !captureLockedFrame(displayIndex, w, h, probe) {
		return nil, errors.New("locked-screen capture returned no image")
	}
	return &LockedDisplayStream{
		Width:        w,
		Height:       h,
		displayIndex: displayIndex,
		frameSize:    frameSize,
		interval:     time.Second / time.Duration(fps),
		next:         time.Now(),
		pending:      probe,
	}, nil
}

// ReadFrame returns a BGRA lock-screen frame at the configured fresh-frame
// interval. The encoder pump supplies the nominal-FPS duplicate frames.
func (s *LockedDisplayStream) ReadFrame(buf []byte, timeoutMs int) (bool, error) {
	if s == nil || s.closed.Load() {
		return false, errors.New("locked-screen capture closed")
	}
	if len(buf) < s.frameSize {
		return false, errors.New("locked-screen frame buffer too small")
	}
	if timeoutMs <= 0 {
		timeoutMs = 1
	}
	deadline := time.Now().Add(time.Duration(timeoutMs) * time.Millisecond)
	for {
		s.mu.Lock()
		if s.closed.Load() {
			s.mu.Unlock()
			return false, errors.New("locked-screen capture closed")
		}
		if s.pending != nil {
			copy(buf, s.pending)
			s.pending = nil
			s.next = time.Now().Add(s.interval)
			s.mu.Unlock()
			return true, nil
		}
		now := time.Now()
		if !now.Before(s.next) {
			s.mu.Unlock()
			if !captureLockedFrame(s.displayIndex, s.Width, s.Height, buf) {
				return false, errors.New("locked-screen capture returned no image")
			}
			s.mu.Lock()
			s.next = time.Now().Add(s.interval)
			s.mu.Unlock()
			return true, nil
		}
		wait := time.Until(s.next)
		if remaining := time.Until(deadline); remaining < wait {
			wait = remaining
		}
		s.mu.Unlock()
		if wait <= 0 {
			if !time.Now().Before(deadline) {
				return false, nil
			}
			continue
		}
		time.Sleep(wait)
		if !time.Now().Before(deadline) {
			s.mu.Lock()
			due := !time.Now().Before(s.next)
			s.mu.Unlock()
			if !due {
				return false, nil
			}
		}
	}
}

// FrameSize returns the byte size of one BGRA frame.
func (s *LockedDisplayStream) FrameSize() int {
	if s == nil {
		return 0
	}
	return s.frameSize
}

// Close stops the lock-screen frame source.
func (s *LockedDisplayStream) Close() error {
	if s == nil {
		return nil
	}
	s.closed.Store(true)
	return nil
}

func captureLockedFrame(displayIndex, width, height int, out []byte) bool {
	if len(out) < width*height*4 || len(out) == 0 {
		return false
	}
	return C.deskpeer_locked_capture_frame(
		C.int(displayIndex),
		C.int(width),
		C.int(height),
		(*C.uchar)(unsafe.Pointer(&out[0])),
		C.size_t(len(out)),
	) != 0
}
