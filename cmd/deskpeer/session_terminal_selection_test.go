package main

import (
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/clipboard"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func TestRemoteShellSelectionCopyShortcutsAndDirectTypingInN4And12T(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	var clipMu sync.Mutex
	var copied []string
	origClipWrite := terminalClipboardWrite
	terminalClipboardWrite = func(txt string) error {
		clipMu.Lock()
		copied = append(copied, txt)
		clipMu.Unlock()
		return nil
	}
	t.Cleanup(func() { terminalClipboardWrite = origClipWrite })

	a, drain := makeTestAppWithUpdateQueue(t, appearanceDark)
	cs := &controllerSession{
		app:        a,
		id:         "sess-term-sel",
		targetName: "DESKTOP-P68O8P6",
		term:       newSessionTerminalStateForKind(protocol.SessionKindShell, "pwsh"),
	}
	var ptyMu sync.Mutex
	var ptySent [][]byte
	cs.term.sendFn = func(msg protocol.TerminalMessage) error {
		if msg.Type == protocol.TerminalMsgInput {
			raw, _ := protocol.DecodeTerminalData(msg.Data)
			ptyMu.Lock()
			ptySent = append(ptySent, raw)
			ptyMu.Unlock()
		}
		return nil
	}
	cs.term.ready.Store(true)
	cs.term.ptyInput.goos = "darwin"
	cs.term.screen.Write([]byte("\x1b[38;2;97;175;239m\ue62a \x1b[1;38;2;198;120;221myangguofeng@DESKTOP-P68O8P6\x1b[0m ~ > echo hello\r\nhello_world_token\r\n"))
	a.session = cs

	// 1. Drag-select "hello_world" on row 1, verify Cmd+C copies ONLY the selected substring.
	padX, padY, fontSize, lineH := float32(12), float32(12), styles.TextSM, float32(1.45)
	charW := fontSize * 0.61
	rowH := fontSize * lineH

	if !cs.handleTerminalPointer(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 1, X: padX + 0.1*charW, Y: padY + 1.2*rowH}, padX, padY, fontSize, lineH) {
		t.Fatal("left pointer down must be handled")
	}
	if !cs.handleTerminalPointer(ui.InputEvent{Kind: ui.InputPointerMove, X: padX + 11.2*charW, Y: padY + 1.2*rowH}, padX, padY, fontSize, lineH) {
		t.Fatal("pointer move during drag must be handled")
	}
	if !cs.handleTerminalPointer(ui.InputEvent{Kind: ui.InputPointerUp, Button: 0, X: padX + 11.2*charW, Y: padY + 1.2*rowH}, padX, padY, fontSize, lineH) {
		t.Fatal("pointer up ending drag must be handled")
	}

	// Right-click (Button=1) MUST return false so ContextMenu opens without clearing selection!
	if cs.handleTerminalPointer(ui.InputEvent{Kind: ui.InputPointerDown, Button: 1, Clicks: 1, X: padX + 2*charW, Y: padY + 1.2*rowH}, padX, padY, fontSize, lineH) {
		t.Fatal("right click must return false so ContextMenu opens")
	}
	if !cs.term.selection.hasSelection() {
		t.Fatal("right click must preserve active selection")
	}

	// Cmd+C (InputCommand "copy") copies exact selection.
	if !cs.handleTerminalInput(ui.InputEvent{Kind: ui.InputCommand, Text: "copy"}) {
		t.Fatal("InputCommand copy must be handled")
	}
	clipMu.Lock()
	if len(copied) != 1 || copied[0] != "hello_world" {
		t.Fatalf("Cmd+C copied = %q, want [\"hello_world\"]", copied)
	}
	clipMu.Unlock()

	// 2. Double-click selects the entire host token, triple-click selects the full row.
	cs.handleTerminalPointer(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 2, X: padX + 6*charW, Y: padY + 0.2*rowH}, padX, padY, fontSize, lineH)
	cs.copyTerminalOutput()
	clipMu.Lock()
	if len(copied) != 2 || copied[1] != "yangguofeng@DESKTOP-P68O8P6" {
		t.Fatalf("double-click Copy = %q, want yangguofeng@DESKTOP-P68O8P6", copied)
	}
	clipMu.Unlock()

	cs.handleTerminalPointer(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 3, X: padX + 2*charW, Y: padY + 1.2*rowH}, padX, padY, fontSize, lineH)
	if !cs.handleTerminalInput(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyC, Mods: ui.Ctrl | ui.Shift}) {
		t.Fatal("Ctrl+Shift+C must be handled")
	}
	clipMu.Lock()
	if len(copied) != 3 || copied[2] != "hello_world_token" {
		t.Fatalf("triple-click + Ctrl+Shift+C = %q, want hello_world_token", copied)
	}
	clipMu.Unlock()

	// 3. On macOS, Ctrl+C ALWAYS sends SIGINT (\x03) and clears selection.
	if !cs.handleTerminalInput(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyC, Mods: ui.Ctrl}) {
		t.Fatal("macOS Ctrl+C must be handled as SIGINT")
	}
	ptyMu.Lock()
	if len(ptySent) != 1 || string(ptySent[0]) != "\x03" {
		t.Fatalf("macOS Ctrl+C bytes = %q, want \\x03", ptySent)
	}
	ptyMu.Unlock()
	if cs.term.selection.hasSelection() {
		t.Fatal("sending PTY input must clear selection")
	}

	// 4. On Windows, Ctrl+C copies & clears when selected, else sends SIGINT (\x03).
	cs.term.ptyInput.goos = "windows"
	cs.handleTerminalInput(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyA, Mods: ui.Ctrl | ui.Shift})
	if !cs.term.selection.hasSelection() {
		t.Fatal("Ctrl+Shift+A must select all")
	}
	if !cs.handleTerminalInput(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyC, Mods: ui.Ctrl}) {
		t.Fatal("Windows Ctrl+C with selection must copy")
	}
	if cs.term.selection.hasSelection() {
		t.Fatal("Windows Ctrl+C copy must clear selection")
	}
	clipMu.Lock()
	if len(copied) != 4 || !strings.Contains(copied[3], "hello_world_token") {
		t.Fatalf("Windows Ctrl+C selection copy = %q", copied)
	}
	clipMu.Unlock()
	if !cs.handleTerminalInput(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyC, Mods: ui.Ctrl}) {
		t.Fatal("Windows Ctrl+C without selection must send SIGINT")
	}
	ptyMu.Lock()
	if len(ptySent) != 2 || string(ptySent[1]) != "\x03" {
		t.Fatalf("Windows Ctrl+C without selection = %q, want second \\x03", ptySent)
	}
	ptyMu.Unlock()

	// 5. Copying selection STILL works after shell has exited!
	cs.term.mu.Lock()
	cs.term.exited = true
	cs.term.mu.Unlock()
	cs.selectAllTerminalOutput()
	drain()
	if !cs.handleTerminalInput(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyC, Mods: ui.Super}) {
		t.Fatal("Cmd+C must work even after shell exited")
	}
	clipMu.Lock()
	if len(copied) != 5 {
		t.Fatalf("expected 5th copy after exit, got %d", len(copied))
	}
	clipMu.Unlock()

	// 6. Both N4 and 12T render Remote Shell RichText with Starship prompt & still allow click-to-type!
	cs.term.mu.Lock()
	cs.term.exited = false
	cs.term.mu.Unlock()
	cs.term.selection.clear()

	for _, preset := range []string{PresetIDN4, "12t"} {
		a.accountPrefs.ThemePreset = preset
		tt := ui.NewTester(func(c *ui.Context) {
			drain()
			if preset == PresetIDN4 {
				a.renderN4SessionView(c)
			} else {
				a.sessionView(c)
			}
		}, 960, 640)
		if !tt.HasText("hello_world_token") || !tt.HasText("yangguofeng@DESKTOP-P68O8P6") {
			t.Fatalf("preset %s missing rendered terminal text; texts=%v", preset, tt.Texts())
		}
		wantFull := "\ue62a yangguofeng@DESKTOP-P68O8P6 ~ > echo hello\nhello_world_token\n█"
		rect, ok := tt.Find(wantFull)
		if !ok {
			t.Fatalf("preset %s could not locate RichText terminal rect; texts=%v", preset, tt.Texts())
		}

		// Live MyGo drag on the rendered RichText row 1 ("hello_world_token") + RightClick ContextMenu "Copy"!
		fSize := float32(12.5)
		lHeight := float32(1.4)
		if preset == PresetIDN4 {
			fSize = styles.TextSM
			lHeight = 1.45
		}
		cw := fSize * 0.61
		rh := fSize * lHeight
		yRow1 := rect.Y + 1.2*rh
		tt.Press(rect.X+0.1*cw, yRow1)
		tt.Move(rect.X+11.2*cw, yRow1)
		tt.Release(rect.X+11.2*cw, yRow1)
		tt.Frame()
		if !cs.term.selection.hasSelection() {
			t.Fatalf("preset %s live MyGo Press+Move+Release did not create selection", preset)
		}
		// Right-click opens native ContextMenu with Copy / Paste / Select all / Clear.
		tt.RightClickAt(rect.X+3*cw, yRow1)
		tt.Frame()
		menuItems := tt.Menu()
		if len(menuItems) == 0 {
			t.Fatalf("preset %s right-click on terminal did not open ContextMenu", preset)
		}
		clipMu.Lock()
		copiedBefore := len(copied)
		clipMu.Unlock()
		if err := tt.ChooseMenuItem("Copy"); err != nil {
			t.Fatalf("preset %s ChooseMenuItem(Copy) failed (menu=%v): %v", preset, menuItems, err)
		}
		tt.Frame()
		clipMu.Lock()
		if len(copied) <= copiedBefore || copied[len(copied)-1] != "hello_world" {
			t.Fatalf("preset %s ContextMenu Copy = %q, want \"hello_world\"", preset, copied[copiedBefore:])
		}
		clipMu.Unlock()

		// Single-click restores direct typing & OS IME input without losing focus.
		ptyMu.Lock()
		before := len(ptySent)
		ptyMu.Unlock()
		tt.ClickAt(rect.X+8, rect.Y+8)
		tt.Frame()
		if active, noIME := tt.TextInputActive(); !active || noIME {
			t.Fatalf("preset %s TextInputActive() = (active=%v, noIME=%v), want (true, false) for OS IME", preset, active, noIME)
		}
		tt.Type("ls")
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		ptyMu.Lock()
		var typed strings.Builder
		for _, chunk := range ptySent[before:] {
			typed.Write(chunk)
		}
		got := typed.String()
		ptyMu.Unlock()
		if !strings.Contains(got, "ls\r") {
			t.Fatalf("preset %s direct typing after clicking RichText terminal = %q, want ls\\r", preset, got)
		}
	}
}

func TestRemoteShellMultiLineComposerPasteBracketedPasteAndChunking(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	threeLineCmd := "[System.Environment]::OSVersion.Version\npnputil /enum-drivers | Select-String -Context 2,2 \"deskpeer\"\nGet-Content \"C:\\ProgramData\\DeskPeer\\service-agent.log\" -Tail 80"
	wantCR := strings.ReplaceAll(threeLineCmd, "\n", "\r") + "\r"

	origRead := terminalClipboardRead
	t.Cleanup(func() { terminalClipboardRead = origRead })

	for _, preset := range []string{PresetIDN4, "12t"} {
		a, drain := makeTestAppWithUpdateQueue(t, appearanceDark)
		a.accountPrefs.ThemePreset = preset
		cs := &controllerSession{
			app:        a,
			id:         "sess-multiline-" + preset,
			targetName: "DESKTOP-P68O8P6",
			term:       newSessionTerminalStateForKind(protocol.SessionKindShell, "pwsh"),
		}
		var mu sync.Mutex
		var sent [][]byte
		cs.term.sendFn = func(msg protocol.TerminalMessage) error {
			if msg.Type == protocol.TerminalMsgInput {
				raw, _ := protocol.DecodeTerminalData(msg.Data)
				mu.Lock()
				sent = append(sent, raw)
				mu.Unlock()
			}
			return nil
		}
		cs.term.ready.Store(true)
		a.session = cs

		tt := ui.NewTester(func(c *ui.Context) {
			drain()
			if preset == PresetIDN4 {
				a.renderN4SessionView(c)
			} else {
				a.sessionView(c)
			}
		}, 960, 640)

		// Click the bottom command composer, paste 3 lines, verify newlines are preserved (NOT flattened!).
		if err := tt.Click("Type command and press Enter…"); err != nil {
			t.Fatalf("preset %s click command composer: %v", preset, err)
		}
		tt.SetClipboard(threeLineCmd)
		tt.Command("paste")
		tt.Frame()

		cs.term.mu.Lock()
		gotDraft := cs.term.draft
		cs.term.mu.Unlock()
		if gotDraft != threeLineCmd {
			t.Fatalf("preset %s multi-line paste into composer was flattened/altered:\ngot:  %q\nwant: %q", preset, gotDraft, threeLineCmd)
		}

		// Pressing Enter submits all 3 lines as CR-separated commands and clears the composer.
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		mu.Lock()
		if len(sent) != 1 || string(sent[0]) != wantCR {
			t.Fatalf("preset %s submitted bytes = %q, want %q", preset, sent, wantCR)
		}
		mu.Unlock()
		cs.term.mu.Lock()
		clearedDraft := cs.term.draft
		cs.term.mu.Unlock()
		if clearedDraft != "" {
			t.Fatalf("preset %s draft not cleared after Enter submit: %q", preset, clearedDraft)
		}

		// Direct terminal paste respects ?2004h bracketed paste and normalizes line endings to CR.
		terminalClipboardRead = func() (clipboard.Kind, []byte, error) {
			return clipboard.KindText, []byte("a\r\nb\nc"), nil
		}
		cs.pasteToTerminal()
		cs.term.screen.Write([]byte("\x1b[?2004h"))
		cs.pasteToTerminal()

		mu.Lock()
		if len(sent) != 3 || string(sent[1]) != "a\rb\rc" || string(sent[2]) != "\x1b[200~a\rb\rc\x1b[201~" {
			t.Fatalf("preset %s direct paste outputs = %q, want [a\\rb\\rc, ESC[200~a\\rb\\rcESC[201~]", preset, sent[1:])
		}
		mu.Unlock()

		// Large multi-line paste chunks to <= protocol.TerminalMaxChunk per frame.
		large := make([]byte, protocol.TerminalMaxChunk+1024)
		for i := range large {
			large[i] = 'x'
		}
		mu.Lock()
		before := len(sent)
		mu.Unlock()
		cs.sendTerminalBytes(large)
		mu.Lock()
		chunks := sent[before:]
		mu.Unlock()
		if len(chunks) != 2 || len(chunks[0]) != protocol.TerminalMaxChunk || len(chunks[1]) != 1024 {
			t.Fatalf("preset %s large paste chunking = %d chunks, want 2 (%d, 1024)", preset, len(chunks), protocol.TerminalMaxChunk)
		}
	}
}
