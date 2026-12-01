//go:build darwin && cgo

package input

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework ApplicationServices -framework CoreGraphics -framework CoreFoundation
#include <ApplicationServices/ApplicationServices.h>
#include <CoreGraphics/CoreGraphics.h>
#include <stdint.h>

static int deskpeer_accessibility_trusted(void) {
	return AXIsProcessTrusted() ? 1 : 0;
}

static void deskpeer_post_mouse_move(double x, double y, int heldButton) {
	CGEventType type = kCGEventMouseMoved;
	CGMouseButton button = kCGMouseButtonLeft;
	if (heldButton == 0) {
		type = kCGEventLeftMouseDragged;
		button = kCGMouseButtonLeft;
	} else if (heldButton == 1) {
		type = kCGEventRightMouseDragged;
		button = kCGMouseButtonRight;
	} else if (heldButton == 2) {
		type = kCGEventOtherMouseDragged;
		button = kCGMouseButtonCenter;
	}
	CGEventRef event = CGEventCreateMouseEvent(NULL, type, CGPointMake(x, y), button);
	if (event) {
		CGEventPost(kCGHIDEventTap, event);
		CFRelease(event);
	}
}

static void deskpeer_post_mouse_button(int button, int down, double x, double y) {
	CGEventType type = kCGEventOtherMouseDown;
	CGMouseButton cgButton = kCGMouseButtonCenter;
	if (button == 0) {
		type = down ? kCGEventLeftMouseDown : kCGEventLeftMouseUp;
		cgButton = kCGMouseButtonLeft;
	} else if (button == 1) {
		type = down ? kCGEventRightMouseDown : kCGEventRightMouseUp;
		cgButton = kCGMouseButtonRight;
	} else if (down) {
		type = kCGEventOtherMouseDown;
	} else {
		type = kCGEventOtherMouseUp;
	}
	CGEventRef event = CGEventCreateMouseEvent(NULL, type, CGPointMake(x, y), cgButton);
	if (event) {
		CGEventPost(kCGHIDEventTap, event);
		CFRelease(event);
	}
}

static void deskpeer_post_scroll(int32_t lines) {
	CGEventRef event = CGEventCreateScrollWheelEvent(NULL, kCGScrollEventUnitLine, 1, lines);
	if (event) {
		CGEventPost(kCGHIDEventTap, event);
		CFRelease(event);
	}
}

static void deskpeer_post_key(uint16_t code, int down) {
	CGEventRef event = CGEventCreateKeyboardEvent(NULL, (CGKeyCode)code, down ? true : false);
	if (event) {
		CGEventPost(kCGHIDEventTap, event);
		CFRelease(event);
	}
}

static void deskpeer_post_unicode(const uint16_t *chars, int length) {
	CGEventRef down = CGEventCreateKeyboardEvent(NULL, 0, true);
	if (down) {
		CGEventKeyboardSetUnicodeString(down, length, (const UniChar *)chars);
		CGEventPost(kCGHIDEventTap, down);
		CFRelease(down);
	}
	CGEventRef up = CGEventCreateKeyboardEvent(NULL, 0, false);
	if (up) {
		CGEventKeyboardSetUnicodeString(up, length, (const UniChar *)chars);
		CGEventPost(kCGHIDEventTap, up);
		CFRelease(up);
	}
}
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"syngnat.top/deskpeer/internal/capture"
)

const (
	darwinInputCacheTTL  = 2 * time.Second
	darwinMaxUnicodeUnit = 20
)

type darwinInjector struct {
	mu           sync.Mutex
	heldMask     uint32
	cachedBounds image.Rectangle
	boundsAt     time.Time
	trustedUntil time.Time
}

func newPlatformInjector() Injector { return &darwinInjector{} }

func (d *darwinInjector) Inject(event Event) error {
	if err := Validate(event); err != nil {
		return err
	}
	if err := d.checkAccessibility(); err != nil {
		return err
	}
	switch event.Type {
	case "mouse":
		return d.injectMouse(event)
	case "key":
		return injectDarwinKey(event)
	case "text":
		units := utf16.Encode([]rune(event.Text))
		if len(units) == 0 {
			return errors.New("text is empty")
		}
		for _, chunk := range chunkUTF16(units, darwinMaxUnicodeUnit) {
			C.deskpeer_post_unicode((*C.uint16_t)(unsafe.Pointer(&chunk[0])), C.int(len(chunk)))
		}
		return nil
	default:
		return ErrUnsupported
	}
}

func (d *darwinInjector) checkAccessibility() error {
	now := time.Now()
	d.mu.Lock()
	trusted := now.Before(d.trustedUntil)
	d.mu.Unlock()
	if trusted {
		return nil
	}
	if C.deskpeer_accessibility_trusted() == 0 {
		return errors.New("macOS Accessibility permission is required for DeskPeer input")
	}
	d.mu.Lock()
	d.trustedUntil = now.Add(darwinInputCacheTTL)
	d.mu.Unlock()
	return nil
}

func (d *darwinInjector) virtualBounds() (image.Rectangle, error) {
	now := time.Now()
	d.mu.Lock()
	if !d.boundsAt.IsZero() && now.Sub(d.boundsAt) < darwinInputCacheTTL && d.cachedBounds.Dx() > 0 && d.cachedBounds.Dy() > 0 {
		bounds := d.cachedBounds
		d.mu.Unlock()
		return bounds, nil
	}
	d.mu.Unlock()

	virtual := capture.VirtualBounds(capture.New().Monitors())
	if virtual.Dx() <= 0 || virtual.Dy() <= 0 {
		return image.Rectangle{}, errors.New("macOS virtual screen bounds are unavailable")
	}
	d.mu.Lock()
	d.cachedBounds = virtual
	d.boundsAt = now
	d.mu.Unlock()
	return virtual, nil
}

func (d *darwinInjector) injectMouse(event Event) error {
	if event.Action == "wheel" {
		if lines := darwinScrollLines(event.Delta); lines != 0 {
			C.deskpeer_post_scroll(C.int32_t(lines))
		}
		return nil
	}
	virtual, err := d.virtualBounds()
	if err != nil {
		return err
	}
	x := float64(virtual.Min.X) + event.X*float64(virtual.Dx()-1)
	y := float64(virtual.Min.Y) + event.Y*float64(virtual.Dy()-1)
	if maxX := float64(virtual.Max.X - 1); x > maxX {
		x = maxX
	} else if minX := float64(virtual.Min.X); x < minX {
		x = minX
	}
	if maxY := float64(virtual.Max.Y - 1); y > maxY {
		y = maxY
	} else if minY := float64(virtual.Min.Y); y < minY {
		y = minY
	}
	if event.Action == "move" {
		d.mu.Lock()
		held := activeHeldButton(d.heldMask)
		d.mu.Unlock()
		C.deskpeer_post_mouse_move(C.double(x), C.double(y), C.int(held))
		return nil
	}
	button, err := darwinButton(event.Button)
	if err != nil {
		return err
	}
	down := event.Action == "down"
	d.mu.Lock()
	if down {
		d.heldMask |= 1 << uint(button)
	} else {
		d.heldMask &^= 1 << uint(button)
	}
	d.mu.Unlock()
	C.deskpeer_post_mouse_button(C.int(button), C.int(boolInt(down)), C.double(x), C.double(y))
	return nil
}

func activeHeldButton(mask uint32) int {
	for button := 0; button < 3; button++ {
		if mask&(1<<uint(button)) != 0 {
			return button
		}
	}
	return -1
}

func (d *darwinInjector) Reset() {
	d.mu.Lock()
	mask := d.heldMask
	d.heldMask = 0
	bounds := d.cachedBounds
	d.mu.Unlock()
	if mask == 0 || d.checkAccessibility() != nil {
		return
	}
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		if vb, err := d.virtualBounds(); err == nil {
			bounds = vb
		}
	}
	x := float64(bounds.Min.X + bounds.Dx()/2)
	y := float64(bounds.Min.Y + bounds.Dy()/2)
	for button := 0; button < 3; button++ {
		if mask&(1<<uint(button)) != 0 {
			C.deskpeer_post_mouse_button(C.int(button), 0, C.double(x), C.double(y))
		}
	}
}

func darwinScrollLines(delta int32) int32 {
	if delta == 0 {
		return 0
	}
	lines := delta / 120
	if lines == 0 {
		if delta < 0 {
			return -1
		}
		return 1
	}
	if lines > 20 {
		return 20
	}
	if lines < -20 {
		return -20
	}
	return lines
}

func injectDarwinKey(event Event) error {
	var code uint16
	var ok bool
	if event.Code != 0 {
		code, ok = hidToMacKeycode(event.Code)
	} else {
		code, ok = keyNameToMacKeycode(event.Key)
	}
	if !ok {
		return fmt.Errorf("unsupported macOS key %q or HID code 0x%x", event.Key, event.Code)
	}
	C.deskpeer_post_key(C.uint16_t(code), C.int(boolInt(event.Action == "down")))
	return nil
}

func darwinButton(button string) (int, error) {
	switch strings.ToLower(strings.TrimSpace(button)) {
	case "", "left":
		return 0, nil
	case "right":
		return 1, nil
	case "middle":
		return 2, nil
	default:
		return 0, errors.New("unsupported mouse button")
	}
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
