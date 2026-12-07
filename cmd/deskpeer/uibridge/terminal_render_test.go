package uibridge

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/terminal"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func TestTerminalSelectionCoordinatesWordsAndExtract(t *testing.T) {
	lines := []string{
		"yangguofeng@DESKTOP-P68O8P6 ~ > Get-Content C:\\ProgramData\\DeskPeer\\service-agent.log",
		"中文测试 alpha beta",
		"line-three",
	}

	// Cell mapping with scroll offset and CJK double-width glyphs.
	fontSize := float32(12.5)
	lineHeight := float32(1.4)
	padX, padY := float32(10), float32(10)
	charW := fontSize * 0.61
	lineH := fontSize * lineHeight

	// Row 1 ("中文测试 alpha beta"): '中'(0..2), '文'(2..4), '测'(4..6), '试'(6..8), ' '(8..9), 'a'(9..10)
	row, col := TerminalCellFromPoint(padX+9.2*charW, padY+1.2*lineH, nil, padX, padY, fontSize, lineHeight, lines)
	if row != 1 || col != 5 {
		t.Fatalf("CJK row cell mapping = (%d,%d), want (1,5) for 'a'", row, col)
	}
	// With scroll.Y = lineH, visual row 0 maps to logical row 1.
	row, _ = TerminalCellFromPoint(padX+0.2*charW, padY+0.2*lineH, &ui.ScrollState{Y: lineH, MaxY: 100}, padX, padY, fontSize, lineHeight, lines)
	if row != 1 {
		t.Fatalf("scrolled row mapping = %d, want 1", row)
	}

	// Double-click word bounds select user@host and Windows paths intact.
	s0, e0 := TerminalWordBounds(lines[0], 5)
	if got := string([]rune(lines[0])[s0:e0]); got != "yangguofeng@DESKTOP-P68O8P6" {
		t.Fatalf("word at host = %q, want yangguofeng@DESKTOP-P68O8P6", got)
	}
	pathIdx := strings.Index(lines[0], "ProgramData")
	s1, e1 := TerminalWordBounds(lines[0], pathIdx)
	if got := string([]rune(lines[0])[s1:e1]); got != `C:\ProgramData\DeskPeer\service-agent.log` {
		t.Fatalf("word at windows path = %q, want full path", got)
	}

	// Forward & reverse multi-line selection extraction.
	selFwd := TerminalSelection{Active: true, StartRow: 1, StartCol: 2, EndRow: 2, EndCol: 4}
	if got := TerminalSelectedText(lines, selFwd); got != "测试 alpha beta\nline" {
		t.Fatalf("forward multi-line extract = %q, want %q", got, "测试 alpha beta\nline")
	}
	selRev := TerminalSelection{Active: true, StartRow: 2, StartCol: 4, EndRow: 1, EndCol: 2}
	if got := TerminalSelectedText(lines, selRev); got != "测试 alpha beta\nline" {
		t.Fatalf("reverse multi-line extract = %q, want %q", got, "测试 alpha beta\nline")
	}
}

func TestBuildTerminalRichSpansPreservesColorsSelectionAndPlainText(t *testing.T) {
	scr := terminal.NewScreen(80, 10)
	scr.Write([]byte("\x1b[38;2;97;175;239m\ue62a \x1b[1;38;2;198;120;221mhost\x1b[0m \x1b[32mOK\x1b[0m\r\n"))
	styled, plain, curRow, curCol, _, _, _ := scr.StyledSnapshot()

	tok := styles.Resolve(true, false)
	sel := TerminalSelection{Active: true, StartRow: 0, StartCol: 2, EndRow: 0, EndCol: 6} // selects "host"
	spans := BuildTerminalRichSpans(styled, plain, curRow, curCol, true, sel, true, tok.ColorStageText, tok.ColorStageSurface)
	if len(spans) == 0 {
		t.Fatal("expected non-empty rich spans")
	}

	var combined strings.Builder
	wantIconColor := styles.ResolveTerminalColor(styles.TerminalColorRGB, 0, 97, 175, 239, true, tok.ColorStageText)
	wantHostColor := styles.ResolveTerminalColor(styles.TerminalColorRGB, 0, 198, 120, 221, true, tok.ColorStageText)
	wantSelBG := styles.TerminalSelectionBG(true)

	var sawIcon, sawSelectedHost bool
	for _, sp := range spans {
		combined.WriteString(sp.Text)
		if sp.Text == "\ue62a " && sp.Color == wantIconColor {
			sawIcon = true
		}
		if sp.Text == "host" && sp.Color == wantHostColor && sp.Weight == 700 && sp.Background == wantSelBG {
			sawSelectedHost = true
		}
	}
	if !sawIcon {
		t.Fatalf("expected Nerd Font icon span with TrueColor RGB(97,175,239); spans=%#v", spans)
	}
	if !sawSelectedHost {
		t.Fatalf("expected selected bold host span with TrueColor + selection BG; spans=%#v", spans)
	}
	if got := combined.String(); got != "\ue62a host OK\n█" {
		t.Fatalf("combined span text = %q, want %q", got, "\ue62a host OK\n█")
	}
}
