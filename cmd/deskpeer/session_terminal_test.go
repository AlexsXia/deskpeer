package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestHeadlessSessionTerminalSkipsVideoCodecFailureAndRendersBothUIs(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	a := newSettingsTestApp(appearanceDark)
	a.quitting.Store(true)

	cs := &controllerSession{
		app:         a,
		targetName:  "Ubuntu-Headless-01",
		permissions: protocol.HeadlessPermissions(),
		heldKeys:    make(map[heldKey]bool),
	}
	cs.enableHeadlessMode("/bin/bash")
	if !cs.setupOfferVideoCodecs(nil) {
		t.Fatal("headless session should skip video codec requirement without failing")
	}

	readyRaw, _ := json.Marshal(protocol.TerminalMessage{
		Type:  protocol.TerminalMsgReady,
		Shell: "/bin/bash",
		Cols:  100,
		Rows:  30,
	})
	cs.handleTerminalMessage(readyRaw)

	outRaw, _ := json.Marshal(protocol.TerminalMessage{
		Type: protocol.TerminalMsgOutput,
		Data: protocol.EncodeTerminalData([]byte("\x1b[32mroot@ubuntu:~#\x1b[0m uname -a\r\nLinux ubuntu 6.8\r\n")),
	})
	cs.handleTerminalMessage(outRaw)

	if !cs.isHeadlessReady() {
		t.Fatal("expected headless session ready after TerminalMsgReady/Output")
	}
	if stage := buildSessionStageStatus(cs, "", ""); stage.Visible {
		t.Fatalf("expected waiting overlay hidden when headless terminal is ready, got %+v", stage)
	}

	snap := cs.terminalSnapshot()
	joined := strings.Join(snap.Lines, "\n")
	if !strings.Contains(joined, "Linux ubuntu 6.8") {
		t.Fatalf("terminal snapshot missing output:\n%s", joined)
	}

	// Render Legacy terminal view cleanly
	a.session = cs
	a.accountPrefs.ThemePreset = "classic"
	ttLegacy := ui.NewTester(a.sessionView, 1200, 760)
	if !ttLegacy.HasText("CLI Terminal · bash") {
		t.Fatal("expected Legacy session view to render CLI Terminal badge")
	}
	if !ttLegacy.HasText("Linux ubuntu 6.8") {
		t.Fatal("expected Legacy session view to render terminal output")
	}

	// Render N4 terminal view cleanly
	a.accountPrefs.ThemePreset = "n4"
	ttN4 := ui.NewTester(a.sessionView, 1200, 760)
	if !ttN4.HasText("CLI Terminal · bash") {
		t.Fatal("expected N4 session view to render CLI Terminal badge")
	}
	if !ttN4.HasText("Linux ubuntu 6.8") {
		t.Fatal("expected N4 session view to render terminal output")
	}
	if ttN4.HasText("Display") {
		t.Fatal("N4 headless CLI toolbar should hide Display popover button")
	}
}
