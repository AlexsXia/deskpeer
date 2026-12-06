package main

import (
	"github.com/egoist/mygo/ui"
)

// encodeAgentPtyInputEvent translates a MyGo InputEvent from a focused PTY canvas
// into raw VT/xterm bytes suitable for AgentMsgPtyInput.
func encodeAgentPtyInputEvent(ev ui.InputEvent) (data []byte, isPaste bool, handled bool) {
	switch ev.Kind {
	case ui.InputCommand:
		if ev.Text == "paste" || ev.Text == "pasteAndMatchStyle" {
			return nil, true, true
		}
		return nil, false, false
	case ui.InputText:
		if ev.Text == "" {
			return nil, false, false
		}
		// Control chords are emitted directly from InputKeyDown; avoid duplicating control chars.
		if ev.Mods&ui.Ctrl != 0 && len(ev.Text) == 1 && ev.Text[0] < 0x20 {
			return nil, false, true
		}
		if ev.Mods&ui.Super != 0 {
			return nil, false, false
		}
		return []byte(ev.Text), false, true
	case ui.InputKeyDown:
		return encodeAgentPtyKeyDown(ev.Key, ev.Mods)
	default:
		return nil, false, false
	}
}

func encodeAgentPtyKeyDown(key ui.Key, mods ui.Modifiers) ([]byte, bool, bool) {
	// Never hijack macOS Cmd / OS Super shortcuts (Cmd+C, Cmd+V, Cmd+Q, etc.).
	if mods&ui.Super != 0 {
		return nil, false, false
	}

	// Control chords (Ctrl+A .. Ctrl+Z, Ctrl+[, Ctrl+\, Ctrl+], Ctrl+Space)
	if mods == ui.Ctrl {
		if key >= ui.KeyA && key <= ui.KeyZ {
			return []byte{byte(1 + (key - ui.KeyA))}, false, true
		}
		switch key {
		case ui.KeyBracketLeft:
			return []byte{0x1b}, false, true
		case ui.KeyBackslash:
			return []byte{0x1c}, false, true
		case ui.KeyBracketRight:
			return []byte{0x1d}, false, true
		case ui.KeySpace:
			return []byte{0x00}, false, true
		}
	}

	// Alt/Meta letter or digit shortcuts (ESC + ascii)
	if mods == ui.Alt {
		if key >= ui.KeyA && key <= ui.KeyZ {
			return []byte{0x1b, byte('a' + (key - ui.KeyA))}, false, true
		}
		if key >= ui.Key0 && key <= ui.Key9 {
			return []byte{0x1b, byte('0' + (key - ui.Key0))}, false, true
		}
	}

	switch key {
	case ui.KeyEnter:
		return []byte{'\r'}, false, true
	case ui.KeyBackspace:
		return []byte{0x7f}, false, true
	case ui.KeyTab:
		if mods == ui.Shift {
			return []byte("\x1b[Z"), false, true
		}
		return []byte{'\t'}, false, true
	case ui.KeyEscape:
		return []byte{0x1b}, false, true
	case ui.KeyDelete:
		return []byte("\x1b[3~"), false, true
	case ui.KeyInsert:
		return []byte("\x1b[2~"), false, true
	case ui.KeyUp:
		return []byte("\x1b[A"), false, true
	case ui.KeyDown:
		return []byte("\x1b[B"), false, true
	case ui.KeyRight:
		return []byte("\x1b[C"), false, true
	case ui.KeyLeft:
		return []byte("\x1b[D"), false, true
	case ui.KeyHome:
		return []byte("\x1b[H"), false, true
	case ui.KeyEnd:
		return []byte("\x1b[F"), false, true
	case ui.KeyPageUp:
		return []byte("\x1b[5~"), false, true
	case ui.KeyPageDown:
		return []byte("\x1b[6~"), false, true
	case ui.KeyF1:
		return []byte("\x1bOP"), false, true
	case ui.KeyF2:
		return []byte("\x1bOQ"), false, true
	case ui.KeyF3:
		return []byte("\x1bOR"), false, true
	case ui.KeyF4:
		return []byte("\x1bOS"), false, true
	case ui.KeyF5:
		return []byte("\x1b[15~"), false, true
	case ui.KeyF6:
		return []byte("\x1b[17~"), false, true
	case ui.KeyF7:
		return []byte("\x1b[18~"), false, true
	case ui.KeyF8:
		return []byte("\x1b[19~"), false, true
	case ui.KeyF9:
		return []byte("\x1b[20~"), false, true
	case ui.KeyF10:
		return []byte("\x1b[21~"), false, true
	case ui.KeyF11:
		return []byte("\x1b[23~"), false, true
	case ui.KeyF12:
		return []byte("\x1b[24~"), false, true
	default:
		// Let InputText deliver regular printable/IME characters cleanly.
		return nil, false, false
	}
}
