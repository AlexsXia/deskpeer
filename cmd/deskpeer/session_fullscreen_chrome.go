package main

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/ui/desktop/icons"
)

const (
	fullscreenChromeRevealEdgePx    float32 = 8
	fullscreenChromeHideThresholdPx float32 = 118
)

func (a *app) reconcileFullscreenChrome(isFullscreen bool) (hidden, peek bool) {
	if a == nil {
		return false, false
	}
	if !isFullscreen {
		a.fullscreenChromeHidden = false
		a.fullscreenChromePeek = false
		return false, false
	}
	return a.fullscreenChromeHidden, a.fullscreenChromePeek
}

func (a *app) canHideFullscreenChrome(cs *controllerSession, stageVisible bool, isFullscreen bool) bool {
	if a == nil || !isFullscreen || cs == nil {
		return false
	}
	if cs.ended.Load() || stageVisible || cs.isNonDesktopMode() || cs.isFileManagerOpen() || a.sessionClosePromptOpen {
		return false
	}
	return true
}

func (a *app) fullscreenChromeKeepAlive(cs *controllerSession) bool {
	if a == nil || cs == nil {
		return false
	}
	return cs.displayPopoverOpen ||
		cs.audioPopoverOpen ||
		cs.actionsPopoverOpen ||
		cs.diagnosticsOpen.Load() ||
		a.sessionClosePromptOpen
}

func (a *app) fullscreenChromeEffectiveState(cs *controllerSession, stageVisible bool, isFullscreen bool) (hidden, peek bool) {
	hidden, peek = a.reconcileFullscreenChrome(isFullscreen)
	if !a.canHideFullscreenChrome(cs, stageVisible, isFullscreen) {
		return false, false
	}
	if hidden && a.fullscreenChromeKeepAlive(cs) {
		peek = true
	}
	return hidden, peek
}

func (a *app) setFullscreenChromeHidden(cs *controllerSession, hidden bool) {
	if a == nil {
		return
	}
	if hidden && !sessionWindowFullscreen(a, cs) {
		hidden = false
	}
	a.fullscreenChromeHidden = hidden
	a.fullscreenChromePeek = false
	if cs != nil {
		if hidden {
			cs.closeAllSessionPopovers()
			hint := shortcutHintLabel(a.shortcutPrefs(), shortcutToggleFullscreen)
			if strings.TrimSpace(hint) != "" {
				cs.showSessionToast(fmt.Sprintf(tr("Top bar hidden — move cursor to top edge or click the top handle to show, press %s to exit fullscreen"), hint), badgeNeutral)
			} else {
				cs.showSessionToast(tr("Top bar hidden — move cursor to top edge or click the top handle to show"), badgeNeutral)
			}
		} else {
			cs.showSessionToast(tr("Top bar pinned"), badgeNeutral)
		}
		cs.markUIStateDirty()
	}
	if win := a.sessionWin.Load(); win != nil {
		win.Invalidate()
	}
}

func (a *app) toggleFullscreenChromeHidden(cs *controllerSession) {
	if a == nil {
		return
	}
	a.setFullscreenChromeHidden(cs, !a.fullscreenChromeHidden)
}

func (a *app) setFullscreenChromePeek(cs *controllerSession, peek bool) {
	if a == nil || !a.fullscreenChromeHidden {
		return
	}
	if !peek && a.fullscreenChromeKeepAlive(cs) {
		return
	}
	if a.fullscreenChromePeek == peek {
		return
	}
	a.fullscreenChromePeek = peek
	if cs != nil {
		cs.markUIStateDirty()
	}
	if win := a.sessionWin.Load(); win != nil {
		win.Invalidate()
	}
}

func (a *app) handleFullscreenChromePointerMove(cs *controllerSession, y float32, heldButton bool) {
	if a == nil || cs == nil || !a.fullscreenChromeHidden {
		return
	}
	if !sessionWindowFullscreen(a, cs) {
		a.reconcileFullscreenChrome(false)
		return
	}
	if heldButton {
		return
	}
	if y <= fullscreenChromeRevealEdgePx {
		a.setFullscreenChromePeek(cs, true)
	} else if a.fullscreenChromePeek && y > fullscreenChromeHideThresholdPx {
		a.setFullscreenChromePeek(cs, false)
	}
}

func (a *app) handleFullscreenChromePointerDown(cs *controllerSession, y float32) {
	if a == nil || cs == nil || !a.fullscreenChromeHidden || !a.fullscreenChromePeek {
		return
	}
	if y > fullscreenChromeHideThresholdPx {
		a.setFullscreenChromePeek(cs, false)
	}
}

func (a *app) render12TFullscreenGrabHandle(c *ui.Context, p palette, cs *controllerSession) {
	ui.Column(c).Absolute().Top(0).Left(0).Right(0).AlignItems(ui.Center).PassThrough().Children(func() {
		btn := ui.ButtonBase(c).
			Key("12t-fs-chrome-handle").
			Label(tr("Show top bar")).
			Width(108).
			Height(20).
			Radius(10).
			Gap(4).
			AlignItems(ui.Center).
			Justify(ui.Center)
		bg := p.Surface
		border := p.Border
		fg := p.Text
		if btn.Hovered() || btn.Pressed() {
			bg = p.Accent
			border = p.AccentBorder
			fg = p.AccentText
		}
		btn.Background(bg).Border(1, border).Children(func() {
			ui.Icon(c, icons.SVG(icons.ChevronDown)).Size(12, 12).TextColor(fg)
			ui.Text(c, tr("Show top bar")).FontSize(12).FontWeight(500).TextColor(fg).SingleLine()
		})
		if btn.Clicked() || btn.Hovered() {
			a.setFullscreenChromePeek(cs, true)
		}
	})
}

func fullscreenToggleTooltip(prefs ShortcutPrefs, isFullscreen bool) string {
	label := "Fullscreen"
	if isFullscreen {
		label = "Exit fullscreen"
	}
	return formatSessionToolTipWithShortcut(label, "", prefs, shortcutToggleFullscreen, runtime.GOOS)
}
