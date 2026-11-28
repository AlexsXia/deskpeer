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

static void deskpeer_post_mouse_move(double x, double y) {
	CGEventRef event = CGEventCreateMouseEvent(NULL, kCGEventMouseMoved, CGPointMake(x, y), kCGMouseButtonLeft);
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
	"strings"
	"unicode/utf16"
	"unsafe"

	"syngnat.top/deskpeer/internal/capture"
)

type darwinInjector struct{}

func newPlatformInjector() Injector { return darwinInjector{} }

func (darwinInjector) Inject(event Event) error {
	if err := Validate(event); err != nil {
		return err
	}
	if C.deskpeer_accessibility_trusted() == 0 {
		return errors.New("macOS Accessibility permission is required for DeskPeer input")
	}
	switch event.Type {
	case "mouse":
		return injectDarwinMouse(event)
	case "key":
		return injectDarwinKey(event)
	case "text":
		units := utf16.Encode([]rune(event.Text))
		if len(units) == 0 {
			return errors.New("text is empty")
		}
		C.deskpeer_post_unicode((*C.uint16_t)(unsafe.Pointer(&units[0])), C.int(len(units)))
		return nil
	default:
		return ErrUnsupported
	}
}

func injectDarwinMouse(event Event) error {
	virtual := capture.VirtualBounds(capture.New().Monitors())
	if virtual.Dx() <= 0 || virtual.Dy() <= 0 {
		return errors.New("macOS virtual screen bounds are unavailable")
	}
	x := float64(virtual.Min.X) + event.X*float64(virtual.Dx())
	y := float64(virtual.Min.Y) + event.Y*float64(virtual.Dy())
	if event.Action == "wheel" {
		lines := int(event.Delta / 120)
		if lines == 0 {
			lines = 1
		}
		if lines > 20 {
			lines = 20
		} else if lines < -20 {
			lines = -20
		}
		C.deskpeer_post_scroll(C.int32_t(lines))
		return nil
	}
	if event.Action == "move" {
		C.deskpeer_post_mouse_move(C.double(x), C.double(y))
		return nil
	}
	button, err := darwinButton(event.Button)
	if err != nil {
		return err
	}
	C.deskpeer_post_mouse_button(C.int(button), C.int(boolInt(event.Action == "down")), C.double(x), C.double(y))
	return nil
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
