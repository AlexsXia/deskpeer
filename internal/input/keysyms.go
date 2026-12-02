package input

import "strings"

const (
	xkBackSpace = 0xff08
	xkTab       = 0xff09
	xkReturn    = 0xff0d
	xkEscape    = 0xff1b
	xkDelete    = 0xffff
	xkInsert    = 0xff63
	xkHome      = 0xff50
	xkEnd       = 0xff57
	xkPageUp    = 0xff55
	xkPageDown  = 0xff56
	xkLeft      = 0xff51
	xkRight     = 0xff53
	xkUp        = 0xff52
	xkDown      = 0xff54
	xkShiftL    = 0xffe1
	xkShiftR    = 0xffe2
	xkControlL  = 0xffe3
	xkControlR  = 0xffe4
	xkAltL      = 0xffe9
	xkAltR      = 0xffea
	xkSuperL    = 0xffeb
	xkSuperR    = 0xffec
)

var hidX11Keysyms = map[uint32]uint32{
	0x28: xkReturn, 0x29: xkEscape, 0x2a: xkBackSpace, 0x2b: xkTab, 0x2c: ' ',
	0x2d: '-', 0x2e: '=', 0x2f: '[', 0x30: ']', 0x31: '\\', 0x33: ';', 0x34: '\'', 0x35: '`',
	0x36: ',', 0x37: '.', 0x38: '/',
	0x3a: 0xffbe, 0x3b: 0xffbf, 0x3c: 0xffc0, 0x3d: 0xffc1,
	0x3e: 0xffc2, 0x3f: 0xffc3, 0x40: 0xffc4, 0x41: 0xffc5,
	0x42: 0xffc6, 0x43: 0xffc7, 0x44: 0xffc8, 0x45: 0xffc9,
	0x49: xkInsert, 0x4a: xkHome, 0x4b: xkPageUp, 0x4c: xkDelete, 0x4d: xkEnd, 0x4e: xkPageDown,
	0x4f: xkRight, 0x50: xkLeft, 0x51: xkDown, 0x52: xkUp,
	0xe0: xkControlL, 0xe1: xkShiftL, 0xe2: xkAltL, 0xe3: xkSuperL,
	0xe4: xkControlR, 0xe5: xkShiftR, 0xe6: xkAltR, 0xe7: xkSuperR,
}

func hidToX11Keysym(code uint32) (uint32, bool) {
	if code >= 0x04 && code <= 0x1d {
		return uint32('a') + code - 0x04, true
	}
	if code == 0x27 {
		return uint32('0'), true
	}
	if code >= 0x1e && code <= 0x26 {
		return uint32('1') + (code - 0x1e), true
	}
	keysym, ok := hidX11Keysyms[code]
	return keysym, ok
}

func keyNameToX11Keysym(key string) (uint32, bool) {
	key = strings.ToLower(strings.TrimSpace(key))
	if len([]rune(key)) == 1 {
		return asciiToX11Keysym([]rune(key)[0])
	}
	keys := map[string]uint32{
		"enter": xkReturn, "return": xkReturn, "escape": xkEscape, "esc": xkEscape,
		"tab": xkTab, "backspace": xkBackSpace, "space": ' ',
		"delete": xkDelete, "insert": xkInsert, "home": xkHome, "end": xkEnd,
		"pageup": xkPageUp, "pagedown": xkPageDown,
		"left": xkLeft, "right": xkRight, "up": xkUp, "down": xkDown,
		"shift": xkShiftL, "ctrl": xkControlL, "control": xkControlL,
		"alt": xkAltL, "meta": xkSuperL, "win": xkSuperL, "super": xkSuperL, "cmd": xkSuperL,
		"f1": 0xffbe, "f2": 0xffbf, "f3": 0xffc0, "f4": 0xffc1,
		"f5": 0xffc2, "f6": 0xffc3, "f7": 0xffc4, "f8": 0xffc5,
		"f9": 0xffc6, "f10": 0xffc7, "f11": 0xffc8, "f12": 0xffc9,
	}
	keysym, ok := keys[key]
	return keysym, ok
}

func asciiToX11Keysym(r rune) (uint32, bool) {
	if r >= 0x20 && r <= 0x7e {
		return uint32(r), true
	}
	switch r {
	case '\n':
		return xkReturn, true
	case '\t':
		return xkTab, true
	}
	return 0, false
}
