//go:build darwin && cgo

package input

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo darwin LDFLAGS: -framework GameController -framework Foundation
#import <Foundation/Foundation.h>
#import <GameController/GameController.h>
#include <math.h>
#include <stdint.h>

typedef struct {
	uint8_t index;
	uint8_t connected;
	uint8_t leftTrigger;
	uint8_t rightTrigger;
	uint32_t buttons;
	int16_t thumbLX;
	int16_t thumbLY;
	int16_t thumbRX;
	int16_t thumbRY;
} deskpeer_gc_report_t;

static int16_t deskpeer_gc_axis_to_i16(float v) {
	if (isnan(v)) return 0;
	if (v >= 1.0f) return 32767;
	if (v <= -1.0f) return -32768;
	long scaled = lrintf(v * 32767.0f);
	if (scaled > 32767) scaled = 32767;
	if (scaled < -32768) scaled = -32768;
	return (int16_t)scaled;
}

static uint8_t deskpeer_gc_trigger_to_u8(float v) {
	if (isnan(v) || v <= 0.0f) return 0;
	if (v >= 1.0f) return 255;
	long scaled = lrintf(v * 255.0f);
	if (scaled < 0) scaled = 0;
	if (scaled > 255) scaled = 255;
	return (uint8_t)scaled;
}

static int deskpeer_gc_poll(deskpeer_gc_report_t *out, int maxReports) {
	if (!out || maxReports <= 0) {
		return 0;
	}
	@autoreleasepool {
		if (![GCController class]) {
			return 0;
		}
		NSArray<GCController *> *controllers = [GCController controllers];
		if (!controllers || controllers.count == 0) {
			return 0;
		}
		int count = 0;
		uint8_t used[4] = {0, 0, 0, 0};
		for (GCController *ctrl in controllers) {
			if (count >= maxReports || count >= 4) {
				break;
			}
			GCExtendedGamepad *gp = ctrl.extendedGamepad;
			if (!gp) {
				continue;
			}
			int idx = -1;
			GCControllerPlayerIndex pIdx = ctrl.playerIndex;
			if (pIdx >= GCControllerPlayerIndex1 && pIdx <= GCControllerPlayerIndex4 && !used[pIdx]) {
				idx = (int)pIdx;
			} else {
				for (int j = 0; j < 4; j++) {
					if (!used[j]) {
						idx = j;
						break;
					}
				}
			}
			if (idx < 0) {
				break;
			}
			used[idx] = 1;

			uint32_t buttons = 0;
			if (gp.dpad.up.pressed)    buttons |= 0x0001;
			if (gp.dpad.down.pressed)  buttons |= 0x0002;
			if (gp.dpad.left.pressed)  buttons |= 0x0004;
			if (gp.dpad.right.pressed) buttons |= 0x0008;
			if (gp.buttonA.pressed)       buttons |= 0x1000;
			if (gp.buttonB.pressed)       buttons |= 0x2000;
			if (gp.buttonX.pressed)       buttons |= 0x4000;
			if (gp.buttonY.pressed)       buttons |= 0x8000;
			if (gp.leftShoulder.pressed)  buttons |= 0x0100;
			if (gp.rightShoulder.pressed) buttons |= 0x0200;
			if (@available(macOS 10.15, *)) {
				if (gp.buttonMenu.pressed) buttons |= 0x0010;
				if ([gp respondsToSelector:@selector(buttonOptions)] && gp.buttonOptions && gp.buttonOptions.pressed) {
					buttons |= 0x0020;
				}
			}
			if (@available(macOS 11.0, *)) {
				if ([gp respondsToSelector:@selector(buttonHome)] && gp.buttonHome && gp.buttonHome.pressed) {
					buttons |= 0x0400;
				}
			}
			if (@available(macOS 10.14.1, *)) {
				if ([gp respondsToSelector:@selector(leftThumbstickButton)] && gp.leftThumbstickButton && gp.leftThumbstickButton.pressed) {
					buttons |= 0x0040;
				}
				if ([gp respondsToSelector:@selector(rightThumbstickButton)] && gp.rightThumbstickButton && gp.rightThumbstickButton.pressed) {
					buttons |= 0x0080;
				}
			}

			deskpeer_gc_report_t rep;
			rep.index = (uint8_t)idx;
			rep.connected = 1;
			rep.buttons = buttons;
			rep.leftTrigger = deskpeer_gc_trigger_to_u8(gp.leftTrigger.value);
			rep.rightTrigger = deskpeer_gc_trigger_to_u8(gp.rightTrigger.value);
			rep.thumbLX = deskpeer_gc_axis_to_i16(gp.leftThumbstick.xAxis.value);
			rep.thumbLY = deskpeer_gc_axis_to_i16(gp.leftThumbstick.yAxis.value);
			rep.thumbRX = deskpeer_gc_axis_to_i16(gp.rightThumbstick.xAxis.value);
			rep.thumbRY = deskpeer_gc_axis_to_i16(gp.rightThumbstick.yAxis.value);
			out[count++] = rep;
		}
		return count;
	}
}
*/
import "C"

import (
	"errors"
	"sync"
)

type darwinGamepadReader struct {
	mu            sync.Mutex
	closed        bool
	prevConnected [MaxGamepads]bool
}

func newPlatformGamepadReader() GamepadReader {
	return &darwinGamepadReader{}
}

func (r *darwinGamepadReader) Poll() ([]GamepadReport, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, errors.New("gamepad reader is closed")
	}
	var raw [MaxGamepads]C.deskpeer_gc_report_t
	n := int(C.deskpeer_gc_poll(&raw[0], C.int(MaxGamepads)))

	var active [MaxGamepads]bool
	var reports []GamepadReport
	for i := 0; i < n; i++ {
		idx := uint8(raw[i].index)
		if idx >= MaxGamepads {
			continue
		}
		active[idx] = true
		r.prevConnected[idx] = true
		reports = append(reports, GamepadReport{
			Index:        idx,
			Connected:    raw[i].connected != 0,
			Buttons:      uint32(raw[i].buttons),
			LeftTrigger:  uint8(raw[i].leftTrigger),
			RightTrigger: uint8(raw[i].rightTrigger),
			ThumbLX:      int16(raw[i].thumbLX),
			ThumbLY:      int16(raw[i].thumbLY),
			ThumbRX:      int16(raw[i].thumbRX),
			ThumbRY:      int16(raw[i].thumbRY),
		})
	}
	for i := uint8(0); i < MaxGamepads; i++ {
		if !active[i] && r.prevConnected[i] {
			r.prevConnected[i] = false
			reports = append(reports, GamepadReport{
				Index:     i,
				Connected: false,
			})
		}
	}
	return reports, nil
}

func (r *darwinGamepadReader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	return nil
}
