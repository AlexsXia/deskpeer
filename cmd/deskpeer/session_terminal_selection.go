package main

import (
	"runtime"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/clipboard"
	"syngnat.top/deskpeer/internal/terminal"
)

const maxTerminalDisplayLines = 400

var terminalClipboardWrite = func(txt string) error {
	return clipboard.New().Write(clipboard.KindText, []byte(txt))
}

var terminalClipboardRead = func() (clipboard.Kind, []byte, error) {
	return clipboard.New().Read()
}

func windowedTerminalSnapshot(scr *terminal.Screen) (styled []terminal.StyledLine, plain []string, curRow, curCol int, title string) {
	if scr == nil {
		return nil, nil, 0, 0, ""
	}
	styled, plain, curRow, curCol, _, _, title = scr.StyledSnapshot()
	if len(plain) > maxTerminalDisplayLines {
		drop := len(plain) - maxTerminalDisplayLines
		plain = plain[drop:]
		if drop <= len(styled) {
			styled = styled[drop:]
		}
		curRow -= drop
		if curRow < 0 {
			curRow = 0
		}
	}
	return styled, plain, curRow, curCol, title
}

type terminalSelectionController struct {
	mu       sync.Mutex
	sel      uibridge.TerminalSelection
	dragging bool
}

func (c *terminalSelectionController) snapshot() uibridge.TerminalSelection {
	if c == nil {
		return uibridge.TerminalSelection{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sel
}

func (c *terminalSelectionController) clear() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	had := c.sel.Active || c.dragging
	c.sel = uibridge.TerminalSelection{}
	c.dragging = false
	return had
}

func (c *terminalSelectionController) hasSelection() bool {
	_, _, _, _, ok := c.snapshot().Normalized()
	return ok
}

func (c *terminalSelectionController) selectAll(lines []string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dragging = false
	if len(lines) == 0 {
		c.sel = uibridge.TerminalSelection{}
		return
	}
	lastRow := len(lines) - 1
	c.sel = uibridge.TerminalSelection{
		Active:   true,
		StartRow: 0,
		StartCol: 0,
		EndRow:   lastRow,
		EndCol:   len([]rune(lines[lastRow])),
	}
}

func (c *terminalSelectionController) selectedText(lines []string) string {
	return uibridge.TerminalSelectedText(lines, c.snapshot())
}

func (c *terminalSelectionController) handlePointer(
	ev ui.InputEvent,
	scroll *ui.ScrollState,
	padX, padY, fontSize, lineHeight float32,
	lines []string,
) bool {
	if c == nil {
		return false
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		// Leave secondary/right-click unhandled so MyGo opens the terminal ContextMenu.
		if ev.Button != 0 {
			return false
		}
		row, col := uibridge.TerminalCellFromPoint(ev.X, ev.Y, scroll, padX, padY, fontSize, lineHeight, lines)
		c.mu.Lock()
		if len(lines) == 0 {
			c.sel = uibridge.TerminalSelection{}
			c.dragging = false
		} else if ev.Clicks >= 3 {
			c.sel = uibridge.TerminalSelection{
				Active:   true,
				StartRow: row,
				StartCol: 0,
				EndRow:   row,
				EndCol:   len([]rune(lines[row])),
			}
			c.dragging = false
		} else if ev.Clicks == 2 {
			startCol, endCol := uibridge.TerminalWordBounds(lines[row], col)
			c.sel = uibridge.TerminalSelection{
				Active:   true,
				StartRow: row,
				StartCol: startCol,
				EndRow:   row,
				EndCol:   endCol,
			}
			c.dragging = false
		} else {
			c.sel = uibridge.TerminalSelection{
				Active:   true,
				StartRow: row,
				StartCol: col,
				EndRow:   row,
				EndCol:   col,
			}
			c.dragging = true
		}
		c.mu.Unlock()
		return true

	case ui.InputPointerMove:
		c.mu.Lock()
		if !c.dragging {
			c.mu.Unlock()
			return false
		}
		c.mu.Unlock()
		row, col := uibridge.TerminalCellFromPoint(ev.X, ev.Y, scroll, padX, padY, fontSize, lineHeight, lines)
		c.mu.Lock()
		if c.dragging {
			c.sel.Active = true
			c.sel.EndRow = row
			c.sel.EndCol = col
		}
		c.mu.Unlock()
		return true

	case ui.InputPointerUp:
		c.mu.Lock()
		if !c.dragging {
			c.mu.Unlock()
			return false
		}
		c.dragging = false
		if ev.Canceled || (c.sel.StartRow == c.sel.EndRow && c.sel.StartCol == c.sel.EndCol) {
			c.sel = uibridge.TerminalSelection{}
		}
		c.mu.Unlock()
		return true

	default:
		return false
	}
}

func (c *terminalSelectionController) handleSelectionInput(
	ev ui.InputEvent,
	goos string,
	lines []string,
	copyFn func(string),
) (handled bool) {
	if c == nil {
		return false
	}
	if goos == "" {
		goos = runtime.GOOS
	}
	switch ev.Kind {
	case ui.InputCommand:
		switch ev.Text {
		case "copy":
			if txt := c.selectedText(lines); txt != "" {
				if copyFn != nil {
					copyFn(txt)
				}
				return true
			}
			return false
		case "selectAll":
			c.selectAll(lines)
			return true
		}
	case ui.InputKeyDown:
		if ev.Mods == ui.Super && ev.Key == ui.KeyC {
			if txt := c.selectedText(lines); txt != "" {
				if copyFn != nil {
					copyFn(txt)
				}
				return true
			}
			return false
		}
		if ev.Mods == ui.Super && ev.Key == ui.KeyA {
			c.selectAll(lines)
			return true
		}
		if ev.Mods == (ui.Ctrl|ui.Shift) && ev.Key == ui.KeyC {
			if txt := c.selectedText(lines); txt != "" && copyFn != nil {
				copyFn(txt)
			}
			return true
		}
		if ev.Mods == (ui.Ctrl|ui.Shift) && ev.Key == ui.KeyA {
			c.selectAll(lines)
			return true
		}
		if goos != "darwin" && ev.Mods == ui.Ctrl && ev.Key == ui.KeyC && c.hasSelection() {
			txt := c.selectedText(lines)
			c.clear()
			if txt != "" && copyFn != nil {
				copyFn(txt)
			}
			return true
		}
	}
	return false
}

func (cs *controllerSession) copyTerminalTextToClipboard(txt string) {
	if cs == nil || strings.TrimRight(txt, "\n") == "" {
		return
	}
	if err := terminalClipboardWrite(txt); err != nil {
		cs.showSessionToast(tr("Copy failed"), badgeDanger)
		return
	}
	cs.showSessionToast(tr("Copied to clipboard"), badgeSuccess)
}

func (cs *controllerSession) handleTerminalPointer(ev ui.InputEvent, padX, padY, fontSize, lineHeight float32) bool {
	ts := cs.ensureTerminalState()
	if ts == nil {
		return false
	}
	_, lines, _, _, _ := windowedTerminalSnapshot(ts.screen)
	return ts.selection.handlePointer(ev, &ts.scroll, padX, padY, fontSize, lineHeight, lines)
}

func (cs *controllerSession) selectAllTerminalOutput() {
	ts := cs.ensureTerminalState()
	if ts == nil {
		return
	}
	_, lines, _, _, _ := windowedTerminalSnapshot(ts.screen)
	ts.selection.selectAll(lines)
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) handleAgentPtyPointer(ev ui.InputEvent, padX, padY, fontSize, lineHeight float32) bool {
	as := cs.ensureAgentState()
	if as == nil {
		return false
	}
	_, lines, _, _, _ := windowedTerminalSnapshot(as.ptyScreen)
	return as.ptySelection.handlePointer(ev, &as.ptyScroll, padX, padY, fontSize, lineHeight, lines)
}

func (cs *controllerSession) selectAllAgentPtyOutput() {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	_, lines, _, _, _ := windowedTerminalSnapshot(as.ptyScreen)
	as.ptySelection.selectAll(lines)
	cs.updateSessionUI(func() {})
}
