package main

import (
	"fmt"
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	sessionFitContain = 0 // proportional fit (no distortion)
	sessionFitFill    = 1 // fill viewport edge-to-edge (no black bars)
	sessionFitActual  = 2 // 1:1 native physical pixel size
)

const (
	sessionWindowMinW    = 720
	sessionWindowMinH    = 480
	sessionChrome12TW    = 0  // 12T video stage runs edge-to-edge horizontally
	sessionChrome12TH    = 76 // 40px tab bar + 1px divider + 34px top bar + 1px divider
	sessionChromeN4W     = 24 // 12px left + 12px right stage padding
	sessionChromeN4H     = 97 // 40px tab bar + 1px divider + 44px top bar + 12px bottom padding
	sessionAspectSnapTol = 12 // skip micro-resizes within 12px of exact ratio
)

func gcdInt(a, b int) int {
	if a < 0 {
		a = -a
	}
	if b < 0 {
		b = -b
	}
	for b != 0 {
		a, b = b, a%b
	}
	if a == 0 {
		return 1
	}
	return a
}

// computeAspectFitWindowSize trims only the excess black-bar axis of a
// non-maximized session window so the video viewport matches frameW:frameH
// without ever growing past the user's current window envelope.
func computeAspectFitWindowSize(curW, curH, frameW, frameH, chromeW, chromeH, minW, minH int) (targetW, targetH int, changed bool) {
	if curW <= 0 || curH <= 0 || frameW <= 0 || frameH <= 0 {
		return curW, curH, false
	}
	if chromeW < 0 {
		chromeW = 0
	}
	if chromeH < 0 {
		chromeH = 0
	}
	viewW := curW - chromeW
	viewH := curH - chromeH
	if viewW <= 0 || viewH <= 0 {
		return curW, curH, false
	}
	targetW, targetH = curW, curH
	// Compare viewW/viewH vs frameW/frameH using exact cross-multiplication.
	if int64(viewW)*int64(frameH) > int64(viewH)*int64(frameW) {
		// Window is wider than remote aspect (left/right pillarboxes) -> trim width.
		idealW := int(math.Round(float64(viewH)*float64(frameW)/float64(frameH))) + chromeW
		if idealW < minW {
			idealW = minW
		}
		if curW-idealW > sessionAspectSnapTol {
			targetW = idealW
			return targetW, targetH, true
		}
		return curW, curH, false
	}
	// Window is taller than remote aspect (top/bottom letterboxes) -> trim height.
	idealH := int(math.Round(float64(viewW)*float64(frameH)/float64(frameW))) + chromeH
	if idealH < minH {
		idealH = minH
	}
	if curH-idealH > sessionAspectSnapTol {
		targetH = idealH
		return targetW, targetH, true
	}
	return curW, curH, false
}

func (cs *controllerSession) videoImageFit() ui.Fit {
	if cs != nil && cs.fitMode == sessionFitFill {
		return ui.FillBox
	}
	return ui.Contain
}

func (cs *controllerSession) setFitMode(mode int) {
	if cs == nil {
		return
	}
	if mode != sessionFitFill && mode != sessionFitActual {
		mode = sessionFitContain
	}
	if cs.fitMode == mode {
		return
	}
	cs.fitMode = mode
	cs.fitModeAtomic.Store(int32(mode))
	if mode == sessionFitActual {
		cs.actualPanX = 0.5
		cs.actualPanY = 0.5
	}
	cs.markUIStateDirty()
	if mode == sessionFitActual {
		cs.stopPrescaleTimer()
		cs.mu.Lock()
		running := cs.videoDecoderStarted
		cs.mu.Unlock()
		if running && !cs.closed.Load() {
			go cs.syncVideoDecoder()
		}
	} else {
		cs.schedulePrescaleSync()
	}
	if cs.app != nil {
		cs.app.invalidateSessionWindow()
	}
}

func (cs *controllerSession) sessionChromeInsets() (int, int) {
	if cs != nil && cs.app != nil && cs.app.isN4Active() {
		return sessionChromeN4W, sessionChromeN4H
	}
	return sessionChrome12TW, sessionChrome12TH
}

func (cs *controllerSession) remoteFrameSize() (int, int) {
	if cs == nil {
		return 0, 0
	}
	w := int(cs.remoteVideoWidth.Load())
	h := int(cs.remoteVideoHeight.Load())
	if w > 0 && h > 0 {
		return w, h
	}
	if cs.bitmap != nil {
		return cs.bitmap.Size()
	}
	return 0, 0
}

// maybeAutoSnapWindowAspect trims empty black bars automatically once per
// remote aspect ratio (initial frame or monitor aspect change) when windowed.
func (cs *controllerSession) maybeAutoSnapWindowAspect() {
	if cs == nil || cs.app == nil || cs.fitMode == sessionFitFill || cs.fitMode == sessionFitActual {
		return
	}
	if cs.isNonDesktopMode() || cs.isFileManagerOpen() || cs.diagnosticsOpen.Load() || !cs.isActiveTab() {
		return
	}
	frameW, frameH := cs.remoteFrameSize()
	if frameW <= 0 || frameH <= 0 {
		return
	}
	g := gcdInt(frameW, frameH)
	arW, arH := frameW/g, frameH/g
	if cs.lastSnappedAspectW == arW && cs.lastSnappedAspectH == arH {
		return
	}
	win := cs.app.sessionWin.Load()
	if win == nil {
		return
	}
	cs.lastSnappedAspectW = arW
	cs.lastSnappedAspectH = arH
	// Queue via win.Update so we never trigger a native resize synchronously
	// inside the ui.View draw/layout pass.
	win.Update(func() {
		if cs.closed.Load() || win.IsDestroyed() || !cs.isActiveTab() || cs.isNonDesktopMode() || cs.isFileManagerOpen() || cs.diagnosticsOpen.Load() || cs.fitMode == sessionFitFill || cs.fitMode == sessionFitActual {
			return
		}
		cs.snapWindowToAspectWithWin(win, frameW, frameH)
	})
}

func (cs *controllerSession) snapWindowToRemoteAspect() {
	if cs == nil || cs.app == nil {
		return
	}
	win := cs.app.sessionWin.Load()
	if win == nil {
		return
	}
	frameW, frameH := cs.remoteFrameSize()
	if frameW <= 0 || frameH <= 0 {
		return
	}
	cs.setFitMode(sessionFitContain)
	win.Update(func() {
		if cs.closed.Load() || win.IsDestroyed() {
			return
		}
		cs.snapWindowToAspectWithWin(win, frameW, frameH)
	})
}

func (cs *controllerSession) snapWindowToAspectWithWin(win *mygo.Window, frameW, frameH int) {
	if win == nil || win.IsDestroyed() || win.IsFullScreen() || win.IsMaximized() {
		return
	}
	curW, curH := win.ContentSize()
	if curW <= 0 || curH <= 0 {
		curW, curH = win.Size()
	}
	chromeW, chromeH := cs.sessionChromeInsets()
	targetW, targetH, changed := computeAspectFitWindowSize(
		curW, curH, frameW, frameH,
		chromeW, chromeH,
		sessionWindowMinW, sessionWindowMinH,
	)
	if !changed {
		return
	}
	win.SetContentSize(targetW, targetH)
}

func (a *app) sessionWindowBackgroundColor() string {
	lightHex, darkHex := "#F6F2F9", "#141117"
	if a != nil && a.isN4Active() {
		lightHex, darkHex = "#EAECF0", "#16181D"
	}
	if a == nil {
		return fmt.Sprintf("light-dark(%s, %s)", lightHex, darkHex)
	}
	switch a.appearance {
	case appearanceLight:
		return lightHex
	case appearanceDark:
		return darkHex
	default:
		return fmt.Sprintf("light-dark(%s, %s)", lightHex, darkHex)
	}
}

func (a *app) syncSessionWindowTheme() {
	if a == nil {
		return
	}
	win := a.sessionWin.Load()
	if win == nil {
		return
	}
	win.SetWindowButtonsTheme(themeSourceForAppearance(a.appearance))
	_ = win.SetBackgroundColor(a.sessionWindowBackgroundColor())
}
