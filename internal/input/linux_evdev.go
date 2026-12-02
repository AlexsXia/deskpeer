package input

import "strings"

var hidLinuxKeycodes = map[uint32]uint16{
	0x04: 30, 0x05: 48, 0x06: 46, 0x07: 32, 0x08: 18, 0x09: 33, 0x0a: 34, 0x0b: 35,
	0x0c: 23, 0x0d: 36, 0x0e: 37, 0x0f: 38, 0x10: 50, 0x11: 49, 0x12: 24, 0x13: 25,
	0x14: 16, 0x15: 19, 0x16: 31, 0x17: 20, 0x18: 22, 0x19: 47, 0x1a: 17, 0x1b: 45,
	0x1c: 21, 0x1d: 44,
	0x1e: 2, 0x1f: 3, 0x20: 4, 0x21: 5, 0x22: 6, 0x23: 7, 0x24: 8, 0x25: 9, 0x26: 10, 0x27: 11,
	0x28: 28, 0x29: 1, 0x2a: 14, 0x2b: 15, 0x2c: 57, 0x2d: 12, 0x2e: 13,
	0x2f: 26, 0x30: 27, 0x31: 43, 0x33: 39, 0x34: 40, 0x35: 41, 0x36: 51, 0x37: 52, 0x38: 53,
	0x39: 58, 0x3a: 59, 0x3b: 60, 0x3c: 61, 0x3d: 62, 0x3e: 63, 0x3f: 64,
	0x40: 65, 0x41: 66, 0x42: 67, 0x43: 68, 0x44: 87, 0x45: 88,
	0x49: 110, 0x4a: 102, 0x4b: 104, 0x4c: 111, 0x4d: 107, 0x4e: 109,
	0x4f: 106, 0x50: 105, 0x51: 108, 0x52: 103,
	0xe0: 29, 0xe1: 42, 0xe2: 56, 0xe3: 125, 0xe4: 97, 0xe5: 54, 0xe6: 100, 0xe7: 126,
}

func hidToLinuxKeycode(code uint32) (uint16, bool) {
	keycode, ok := hidLinuxKeycodes[code]
	return keycode, ok
}

func keyNameToLinuxKeycode(key string) (uint16, bool) {
	key = strings.ToLower(strings.TrimSpace(key))
	if len([]rune(key)) != 1 {
		keys := map[string]uint16{
			"enter": 28, "return": 28, "escape": 1, "esc": 1, "tab": 15, "backspace": 14,
			"space": 57, "delete": 111, "insert": 110, "home": 102, "end": 107,
			"pageup": 104, "pagedown": 109, "left": 105, "right": 106, "up": 103, "down": 108,
			"shift": 42, "ctrl": 29, "control": 29, "alt": 56, "meta": 125, "win": 125, "super": 125, "cmd": 125,
			"f1": 59, "f2": 60, "f3": 61, "f4": 62, "f5": 63, "f6": 64,
			"f7": 65, "f8": 66, "f9": 67, "f10": 68, "f11": 87, "f12": 88,
		}
		keycode, ok := keys[key]
		return keycode, ok
	}
	r := []rune(key)[0]
	if r >= 'a' && r <= 'z' {
		return hidLinuxKeycodes[0x04+uint32(r-'a')], true
	}
	if r >= '0' && r <= '9' {
		if r == '0' {
			return 11, true
		}
		return 2 + uint16(r-'1'), true
	}
	punctuation := map[rune]uint16{
		'-': 12, '=': 13, '[': 26, ']': 27, '\\': 43, ';': 39, '\'': 40, '`': 41, ',': 51, '.': 52, '/': 53, ' ': 57,
	}
	keycode, ok := punctuation[r]
	return keycode, ok
}
