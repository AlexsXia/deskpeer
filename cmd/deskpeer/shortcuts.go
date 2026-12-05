package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

const (
	shortcutToggleFullscreen  = "toggle_fullscreen"
	shortcutSwitchMonitor     = "switch_monitor"
	shortcutSendCtrlAltDel    = "send_ctrl_alt_del"
	shortcutSendFile          = "send_file"
	shortcutToggleSystemAudio = "toggle_system_audio"
	shortcutToggleMic         = "toggle_mic"
	shortcutToggleLocalCursor = "toggle_local_cursor"
	shortcutToggleDiagnostics = "toggle_diagnostics"
	shortcutBossMinimize      = "boss_minimize"
	shortcutDisconnect        = "disconnect"

	crossOSKeyMapAuto = "auto"
	crossOSKeyMapOn   = "on"
	crossOSKeyMapOff  = "off"
)

type shortcutSpec struct {
	ID           string
	Title        string
	Description  string
	DefaultCombo string
}

var shortcutSpecs = []shortcutSpec{
	{
		ID:           shortcutToggleFullscreen,
		Title:        "Toggle Full Screen",
		Description:  "Enter or exit full screen in the remote session window.",
		DefaultCombo: "ctrl+alt+f",
	},
	{
		ID:           shortcutSwitchMonitor,
		Title:        "Switch Display",
		Description:  "Cycle to the next remote monitor when multi-display is available.",
		DefaultCombo: "ctrl+alt+m",
	},
	{
		ID:           shortcutSendCtrlAltDel,
		Title:        "Send Ctrl+Alt+Del",
		Description:  "Send secure attention sequence (SAS) to the remote computer.",
		DefaultCombo: "ctrl+alt+end",
	},
	{
		ID:           shortcutSendFile,
		Title:        "Send File",
		Description:  "Open file picker and transfer files to the remote computer.",
		DefaultCombo: "ctrl+alt+u",
	},
	{
		ID:           shortcutToggleSystemAudio,
		Title:        "Toggle System Sound",
		Description:  "Mute or unmute system audio streamed from the remote computer.",
		DefaultCombo: "ctrl+alt+a",
	},
	{
		ID:           shortcutToggleMic,
		Title:        "Toggle Microphone",
		Description:  "Mute or unmute remote microphone audio playback.",
		DefaultCombo: "ctrl+alt+v",
	},
	{
		ID:           shortcutToggleLocalCursor,
		Title:        "Toggle Local Cursor",
		Description:  "Show or hide your local pointer overlay on the remote screen.",
		DefaultCombo: "ctrl+alt+c",
	},
	{
		ID:           shortcutToggleDiagnostics,
		Title:        "Toggle Diagnostics",
		Description:  "Open or collapse the telemetry and unattended PIN drawer.",
		DefaultCombo: "ctrl+alt+d",
	},
	{
		ID:           shortcutBossMinimize,
		Title:        "Boss Key (Minimize)",
		Description:  "Immediately release remote keys and minimize the session window.",
		DefaultCombo: "ctrl+alt+h",
	},
	{
		ID:           shortcutDisconnect,
		Title:        "Disconnect Session",
		Description:  "Release remote input and close the active remote session.",
		DefaultCombo: "ctrl+alt+q",
	},
}

// ShortcutPrefs stores user-configured desktop session hotkey bindings and
// cross-OS modifier mapping behavior inside LocalUIPrefs.
type ShortcutPrefs struct {
	Enabled       *bool             `json:"enabled,omitempty"`
	CrossOSKeyMap string            `json:"cross_os_key_map,omitempty"`
	Bindings      map[string]string `json:"bindings,omitempty"`
}

func defaultShortcutPrefs() ShortcutPrefs {
	enabled := true
	bindings := make(map[string]string, len(shortcutSpecs))
	for _, spec := range shortcutSpecs {
		bindings[spec.ID] = spec.DefaultCombo
	}
	return ShortcutPrefs{
		Enabled:       &enabled,
		CrossOSKeyMap: crossOSKeyMapAuto,
		Bindings:      bindings,
	}
}

func normalizeCrossOSKeyMap(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case crossOSKeyMapOn:
		return crossOSKeyMapOn
	case crossOSKeyMapOff:
		return crossOSKeyMapOff
	default:
		return crossOSKeyMapAuto
	}
}

func crossOSKeyMapIndex(mode string) int {
	switch normalizeCrossOSKeyMap(mode) {
	case crossOSKeyMapOn:
		return 1
	case crossOSKeyMapOff:
		return 2
	default:
		return 0
	}
}

func crossOSKeyMapFromIndex(idx int) string {
	switch idx {
	case 1:
		return crossOSKeyMapOn
	case 2:
		return crossOSKeyMapOff
	default:
		return crossOSKeyMapAuto
	}
}

func resolveSwapCmdCtrl(mode, localOS, targetPlatform string) bool {
	switch normalizeCrossOSKeyMap(mode) {
	case crossOSKeyMapOn:
		return true
	case crossOSKeyMapOff:
		return false
	default:
		localIsMac := strings.EqualFold(strings.TrimSpace(localOS), "darwin")
		target := strings.TrimSpace(targetPlatform)
		if target == "" {
			return localIsMac
		}
		targetIsMac := strings.EqualFold(target, "darwin")
		return localIsMac != targetIsMac
	}
}

func normalizeShortcutPrefs(in ShortcutPrefs) ShortcutPrefs {
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	out := ShortcutPrefs{
		Enabled:       &enabled,
		CrossOSKeyMap: normalizeCrossOSKeyMap(in.CrossOSKeyMap),
		Bindings:      make(map[string]string, len(shortcutSpecs)),
	}
	usedCombos := make(map[string]string, len(shortcutSpecs))

	// First pass: preserve valid customized bindings or explicitly cleared ("") actions.
	for _, spec := range shortcutSpecs {
		if in.Bindings == nil {
			continue
		}
		raw, present := in.Bindings[spec.ID]
		if !present {
			continue
		}
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			out.Bindings[spec.ID] = ""
			continue
		}
		if canon, ok := canonicalizeShortcut(trimmed); ok && usedCombos[canon] == "" {
			out.Bindings[spec.ID] = canon
			usedCombos[canon] = spec.ID
		}
	}

	// Second pass: populate any missing or invalid entries with conflict-free defaults.
	for _, spec := range shortcutSpecs {
		if _, exists := out.Bindings[spec.ID]; exists {
			continue
		}
		if canon, ok := canonicalizeShortcut(spec.DefaultCombo); ok && usedCombos[canon] == "" {
			out.Bindings[spec.ID] = canon
			usedCombos[canon] = spec.ID
		} else {
			out.Bindings[spec.ID] = ""
		}
	}
	return out
}

func (s ShortcutPrefs) IsEnabled() bool {
	return s.Enabled == nil || *s.Enabled
}

func (s ShortcutPrefs) Binding(actionID string) string {
	if s.Bindings != nil {
		if val, ok := s.Bindings[actionID]; ok {
			return val
		}
	}
	return ""
}

func (s ShortcutPrefs) ActiveCount() int {
	count := 0
	for _, spec := range shortcutSpecs {
		if strings.TrimSpace(s.Binding(spec.ID)) != "" {
			count++
		}
	}
	return count
}

func (s ShortcutPrefs) Clone() ShortcutPrefs {
	enabled := s.IsEnabled()
	bindings := make(map[string]string, len(shortcutSpecs))
	for _, spec := range shortcutSpecs {
		bindings[spec.ID] = s.Binding(spec.ID)
	}
	return ShortcutPrefs{
		Enabled:       &enabled,
		CrossOSKeyMap: normalizeCrossOSKeyMap(s.CrossOSKeyMap),
		Bindings:      bindings,
	}
}

func isAllowedShortcutKey(key string) bool {
	if len(key) == 1 {
		b := key[0]
		return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9')
	}
	switch key {
	case "f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12",
		"enter", "tab", "space", "backspace", "delete", "insert", "home", "end",
		"pageup", "pagedown", "up", "down", "left", "right",
		"minus", "equal", "bracketleft", "bracketright", "backslash",
		"semicolon", "quote", "comma", "period", "slash", "backquote":
		return true
	default:
		return false
	}
}

func isFunctionKeyName(key string) bool {
	switch key {
	case "f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12":
		return true
	default:
		return false
	}
}

func normalizeModifierToken(tok string) string {
	switch strings.ToLower(strings.TrimSpace(tok)) {
	case "ctrl", "control", "ctl":
		return "ctrl"
	case "alt", "option", "opt":
		return "alt"
	case "shift":
		return "shift"
	case "super", "cmd", "command", "meta", "win", "windows":
		return "super"
	default:
		return ""
	}
}

func canonicalizeShortcut(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	parts := strings.Split(raw, "+")
	var hasCtrl, hasAlt, hasShift, hasSuper bool
	var primary string
	for _, part := range parts {
		tok := strings.ToLower(strings.TrimSpace(part))
		if tok == "" {
			return "", false
		}
		if mod := normalizeModifierToken(tok); mod != "" {
			switch mod {
			case "ctrl":
				hasCtrl = true
			case "alt":
				hasAlt = true
			case "shift":
				hasShift = true
			case "super":
				hasSuper = true
			}
			continue
		}
		if primary != "" {
			return "", false
		}
		switch tok {
		case "esc":
			tok = "escape"
		case "return":
			tok = "enter"
		case "del":
			tok = "delete"
		case "ins":
			tok = "insert"
		case "pgup":
			tok = "pageup"
		case "pgdn":
			tok = "pagedown"
		case "-":
			tok = "minus"
		case "=":
			tok = "equal"
		case "[":
			tok = "bracketleft"
		case "]":
			tok = "bracketright"
		case `\`:
			tok = "backslash"
		case ";":
			tok = "semicolon"
		case "'":
			tok = "quote"
		case ",":
			tok = "comma"
		case ".":
			tok = "period"
		case "/":
			tok = "slash"
		case "`":
			tok = "backquote"
		}
		if !isAllowedShortcutKey(tok) {
			return "", false
		}
		primary = tok
	}
	if primary == "" {
		return "", false
	}
	if !hasCtrl && !hasAlt && !hasSuper && !isFunctionKeyName(primary) {
		return "", false
	}
	return buildCanonicalCombo(hasCtrl, hasAlt, hasShift, hasSuper, primary), true
}

func buildCanonicalCombo(hasCtrl, hasAlt, hasShift, hasSuper bool, primary string) string {
	var tokens []string
	if hasCtrl {
		tokens = append(tokens, "ctrl")
	}
	if hasAlt {
		tokens = append(tokens, "alt")
	}
	if hasShift {
		tokens = append(tokens, "shift")
	}
	if hasSuper {
		tokens = append(tokens, "super")
	}
	tokens = append(tokens, primary)
	return strings.Join(tokens, "+")
}

func formatShortcutDisplay(canonical, goos string) string {
	canon, ok := canonicalizeShortcut(canonical)
	if !ok {
		return ""
	}
	parts := strings.Split(canon, "+")
	formatted := make([]string, 0, len(parts))
	for i, part := range parts {
		if i < len(parts)-1 {
			switch part {
			case "ctrl":
				formatted = append(formatted, "Ctrl")
			case "alt":
				if strings.EqualFold(goos, "darwin") {
					formatted = append(formatted, "Option")
				} else {
					formatted = append(formatted, "Alt")
				}
			case "shift":
				formatted = append(formatted, "Shift")
			case "super":
				if strings.EqualFold(goos, "darwin") {
					formatted = append(formatted, "Cmd")
				} else {
					formatted = append(formatted, "Win")
				}
			}
			continue
		}
		formatted = append(formatted, formatShortcutKeyLabel(part))
	}
	return strings.Join(formatted, " + ")
}

func formatShortcutKeyLabel(key string) string {
	switch key {
	case "enter":
		return "Enter"
	case "tab":
		return "Tab"
	case "space":
		return "Space"
	case "backspace":
		return "Backspace"
	case "delete":
		return "Del"
	case "insert":
		return "Ins"
	case "home":
		return "Home"
	case "end":
		return "End"
	case "pageup":
		return "PgUp"
	case "pagedown":
		return "PgDn"
	case "up":
		return "Up"
	case "down":
		return "Down"
	case "left":
		return "Left"
	case "right":
		return "Right"
	case "minus":
		return "-"
	case "equal":
		return "="
	case "bracketleft":
		return "["
	case "bracketright":
		return "]"
	case "backslash":
		return `\`
	case "semicolon":
		return ";"
	case "quote":
		return "'"
	case "comma":
		return ","
	case "period":
		return "."
	case "slash":
		return "/"
	case "backquote":
		return "`"
	default:
		return strings.ToUpper(key)
	}
}

func findShortcutConflict(prefs ShortcutPrefs, targetActionID, candidate string) (string, string) {
	canon, ok := canonicalizeShortcut(candidate)
	if !ok {
		return "", ""
	}
	for _, spec := range shortcutSpecs {
		if spec.ID == targetActionID {
			continue
		}
		if prefs.Binding(spec.ID) == canon {
			return spec.ID, spec.Title
		}
	}
	return "", ""
}

func uiKeyToShortcutKey(key ui.Key) string {
	if s := keyName(key); s != "" {
		return s
	}
	if key >= ui.Key0 && key <= ui.Key9 {
		return string(rune('0' + (key - ui.Key0)))
	}
	switch key {
	case ui.KeyMinus:
		return "minus"
	case ui.KeyEqual:
		return "equal"
	case ui.KeyBracketLeft:
		return "bracketleft"
	case ui.KeyBracketRight:
		return "bracketright"
	case ui.KeyBackslash:
		return "backslash"
	case ui.KeySemicolon:
		return "semicolon"
	case ui.KeyQuote:
		return "quote"
	case ui.KeyComma:
		return "comma"
	case ui.KeyPeriod:
		return "period"
	case ui.KeySlash:
		return "slash"
	case ui.KeyBackquote:
		return "backquote"
	default:
		return ""
	}
}

func codeToShortcutKey(code ui.KeyCode) string {
	switch code {
	case ui.CodeEnter:
		return "enter"
	case ui.CodeEscape:
		return "escape"
	case ui.CodeBackspace:
		return "backspace"
	case ui.CodeTab:
		return "tab"
	case ui.CodeSpace:
		return "space"
	case ui.CodeDelete:
		return "delete"
	case ui.CodeInsert:
		return "insert"
	case ui.CodeHome:
		return "home"
	case ui.CodeEnd:
		return "end"
	case ui.CodePageUp:
		return "pageup"
	case ui.CodePageDown:
		return "pagedown"
	case ui.CodeArrowLeft:
		return "left"
	case ui.CodeArrowRight:
		return "right"
	case ui.CodeArrowUp:
		return "up"
	case ui.CodeArrowDown:
		return "down"
	case ui.CodeMinus:
		return "minus"
	case ui.CodeEqual:
		return "equal"
	case ui.CodeBracketLeft:
		return "bracketleft"
	case ui.CodeBracketRight:
		return "bracketright"
	case ui.CodeBackslash:
		return "backslash"
	case ui.CodeSemicolon:
		return "semicolon"
	case ui.CodeQuote:
		return "quote"
	case ui.CodeBackquote:
		return "backquote"
	case ui.CodeComma:
		return "comma"
	case ui.CodePeriod:
		return "period"
	case ui.CodeSlash:
		return "slash"
	case ui.CodeF1:
		return "f1"
	case ui.CodeF2:
		return "f2"
	case ui.CodeF3:
		return "f3"
	case ui.CodeF4:
		return "f4"
	case ui.CodeF5:
		return "f5"
	case ui.CodeF6:
		return "f6"
	case ui.CodeF7:
		return "f7"
	case ui.CodeF8:
		return "f8"
	case ui.CodeF9:
		return "f9"
	case ui.CodeF10:
		return "f10"
	case ui.CodeF11:
		return "f11"
	case ui.CodeF12:
		return "f12"
	}
	if code >= ui.CodeDigit0 && code <= ui.CodeDigit9 {
		return string(rune('0' + (code - ui.CodeDigit0)))
	}
	if code >= ui.CodeKeyA && code <= ui.CodeKeyZ {
		return string(rune('a' + (code - ui.CodeKeyA)))
	}
	return ""
}

func isModifierOnlyInput(ev ui.InputEvent) bool {
	switch ev.Code {
	case ui.CodeControlLeft, ui.CodeControlRight,
		ui.CodeAltLeft, ui.CodeAltRight,
		ui.CodeShiftLeft, ui.CodeShiftRight,
		ui.CodeSuperLeft, ui.CodeSuperRight,
		ui.CodeCapsLock:
		return true
	}
	return ev.Key == ui.KeyUnknown && ev.PhysicalKey == ui.KeyUnknown && codeToShortcutKey(ev.Code) == ""
}

// shortcutPrimaryKey resolves the logical primary key name for both shortcut
// recording and runtime session matching, handling macOS Option dead-key layouts.
func shortcutPrimaryKey(ev ui.InputEvent) string {
	// Prefer PhysicalKey or Code when Option/Alt or Ctrl transforms ev.Key on macOS
	// (e.g., Option+F produces 'ƒ' or KeyUnknown rather than KeyF).
	if ev.Mods&(ui.Alt|ui.Ctrl|ui.Super) != 0 || ev.Key == ui.KeyUnknown {
		if k := uiKeyToShortcutKey(ev.PhysicalKey); k != "" {
			return k
		}
		if k := codeToShortcutKey(ev.Code); k != "" {
			return k
		}
	}
	if k := uiKeyToShortcutKey(ev.Key); k != "" {
		return k
	}
	if k := uiKeyToShortcutKey(ev.PhysicalKey); k != "" {
		return k
	}
	return codeToShortcutKey(ev.Code)
}

func shortcutComboFromEvent(ev ui.InputEvent) string {
	primary := shortcutPrimaryKey(ev)
	if primary == "" {
		return ""
	}
	hasCtrl := ev.Mods&ui.Ctrl != 0
	hasAlt := ev.Mods&ui.Alt != 0
	hasShift := ev.Mods&ui.Shift != 0
	hasSuper := ev.Mods&ui.Super != 0
	return buildCanonicalCombo(hasCtrl, hasAlt, hasShift, hasSuper, primary)
}

func shortcutFromInputEvent(ev ui.InputEvent) (combo string, isModifierOnly, isCancel, isClear bool, errMsg string) {
	if ev.Kind != ui.InputKeyDown {
		return "", false, false, false, ""
	}
	if isModifierOnlyInput(ev) {
		return "", true, false, false, ""
	}
	primary := shortcutPrimaryKey(ev)
	noMods := ev.Mods&(ui.Ctrl|ui.Alt|ui.Shift|ui.Super) == 0
	if noMods && primary == "escape" {
		return "", false, true, false, ""
	}
	if noMods && (primary == "backspace" || primary == "delete") {
		return "", false, false, true, ""
	}
	if !isAllowedShortcutKey(primary) {
		return "", false, false, false, "Use Ctrl, Alt, or Cmd with a key, or press F1–F12."
	}
	hasCtrl := ev.Mods&ui.Ctrl != 0
	hasAlt := ev.Mods&ui.Alt != 0
	hasSuper := ev.Mods&ui.Super != 0
	if !hasCtrl && !hasAlt && !hasSuper && !isFunctionKeyName(primary) {
		return "", false, false, false, "Use Ctrl, Alt, or Cmd with a key, or press F1–F12."
	}
	return shortcutComboFromEvent(ev), false, false, false, ""
}

func matchShortcutAction(prefs ShortcutPrefs, ev ui.InputEvent) (string, bool) {
	if !prefs.IsEnabled() || ev.Kind != ui.InputKeyDown || ev.Repeat {
		return "", false
	}
	if isModifierOnlyInput(ev) {
		return "", false
	}
	candidate := shortcutComboFromEvent(ev)
	if candidate == "" {
		return "", false
	}
	for _, spec := range shortcutSpecs {
		if prefs.Binding(spec.ID) == candidate {
			return spec.ID, true
		}
	}
	return "", false
}

func formatSessionToolTipWithShortcut(label, desc string, prefs ShortcutPrefs, actionID, goos string) string {
	base := tr(label)
	if desc != "" {
		base = tr(desc)
	}
	if !prefs.IsEnabled() {
		return base
	}
	binding := prefs.Binding(actionID)
	if binding == "" {
		return base
	}
	disp := formatShortcutDisplay(binding, goos)
	if disp == "" {
		return base
	}
	return fmt.Sprintf("%s (%s)", base, disp)
}

func shortcutKeyToUIKey(primary string) ui.Key {
	if len(primary) == 1 {
		b := primary[0]
		if b >= 'a' && b <= 'z' {
			return ui.KeyA + ui.Key(b-'a')
		}
		if b >= '0' && b <= '9' {
			return ui.Key0 + ui.Key(b-'0')
		}
	}
	switch primary {
	case "f1":
		return ui.KeyF1
	case "f2":
		return ui.KeyF2
	case "f3":
		return ui.KeyF3
	case "f4":
		return ui.KeyF4
	case "f5":
		return ui.KeyF5
	case "f6":
		return ui.KeyF6
	case "f7":
		return ui.KeyF7
	case "f8":
		return ui.KeyF8
	case "f9":
		return ui.KeyF9
	case "f10":
		return ui.KeyF10
	case "f11":
		return ui.KeyF11
	case "f12":
		return ui.KeyF12
	case "enter":
		return ui.KeyEnter
	case "tab":
		return ui.KeyTab
	case "space":
		return ui.KeySpace
	case "backspace":
		return ui.KeyBackspace
	case "delete":
		return ui.KeyDelete
	case "insert":
		return ui.KeyInsert
	case "home":
		return ui.KeyHome
	case "end":
		return ui.KeyEnd
	case "pageup":
		return ui.KeyPageUp
	case "pagedown":
		return ui.KeyPageDown
	case "up":
		return ui.KeyUp
	case "down":
		return ui.KeyDown
	case "left":
		return ui.KeyLeft
	case "right":
		return ui.KeyRight
	case "minus":
		return ui.KeyMinus
	case "equal":
		return ui.KeyEqual
	case "bracketleft":
		return ui.KeyBracketLeft
	case "bracketright":
		return ui.KeyBracketRight
	case "backslash":
		return ui.KeyBackslash
	case "semicolon":
		return ui.KeySemicolon
	case "quote":
		return ui.KeyQuote
	case "comma":
		return ui.KeyComma
	case "period":
		return ui.KeyPeriod
	case "slash":
		return ui.KeySlash
	case "backquote":
		return ui.KeyBackquote
	default:
		return ui.KeyUnknown
	}
}

func parseShortcutForMyGo(raw string) (ui.Modifiers, ui.Key, ui.KeyCode, bool) {
	canon, ok := canonicalizeShortcut(raw)
	if !ok {
		return 0, ui.KeyUnknown, ui.CodeUnknown, false
	}
	parts := strings.Split(canon, "+")
	if len(parts) == 0 {
		return 0, ui.KeyUnknown, ui.CodeUnknown, false
	}
	var mods ui.Modifiers
	for i := 0; i < len(parts)-1; i++ {
		switch parts[i] {
		case "ctrl":
			mods |= ui.Ctrl
		case "alt":
			mods |= ui.Alt
		case "shift":
			mods |= ui.Shift
		case "super":
			mods |= ui.Super
		}
	}
	key := shortcutKeyToUIKey(parts[len(parts)-1])
	if key == ui.KeyUnknown {
		return 0, ui.KeyUnknown, ui.CodeUnknown, false
	}
	return mods, key, keyNameCode(key), true
}
