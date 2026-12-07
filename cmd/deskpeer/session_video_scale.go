package main

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	// Engage FFmpeg background Lanczos downscaling for 4:4:4 RGBA before MyGo's
	// synchronous main-thread halveInto() threshold (shrink >= 2.0).
	prescale444EngageShrink    = 1.95
	prescale444DisengageShrink = 1.75
	prescale444SafetyShrink    = 1.90
	prescale444MinChangeRatio  = 0.12
	prescale444MinSide         = 64
	prescale444SyncDebounce    = 350 * time.Millisecond
	displayScaleCacheTTL       = 500 * time.Millisecond
)

func evenClampInt(v, lo, hi int) int {
	if hi < lo {
		hi = lo
	}
	if v < lo {
		v = lo
	}
	if v > hi {
		v = hi
	}
	if v > 2 && v%2 != 0 {
		if v+1 <= hi {
			v++
		} else {
			v--
		}
	}
	return v
}

// compute444PrescaleTarget decides whether 4:4:4 software RGBA decode should
// pre-scale inside FFmpeg (flags=lanczos) to avoid MyGo's main-thread CPU
// halveInto() stall when physical shrink approaches 2.0x. Hysteresis prevents
// rapid FFmpeg restarts during interactive window resizing.
func compute444PrescaleTarget(srcW, srcH, physW, physH, prevOutW, prevOutH, fitMode int) (outW, outH int, prescaled bool) {
	if srcW <= 0 || srcH <= 0 {
		return srcW, srcH, false
	}
	if physW <= 0 || physH <= 0 || fitMode == sessionFitActual {
		return srcW, srcH, false
	}
	var drawW, drawH float64
	if fitMode == sessionFitFill {
		drawW = float64(physW)
		drawH = float64(physH)
	} else {
		scale := math.Min(float64(physW)/float64(srcW), float64(physH)/float64(srcH))
		drawW = float64(srcW) * scale
		drawH = float64(srcH) * scale
	}
	if drawW <= 0 || drawH <= 0 {
		return srcW, srcH, false
	}
	shrink := math.Min(float64(srcW)/drawW, float64(srcH)/drawH)
	wasPrescaled := prevOutW > 0 && prevOutH > 0 && (prevOutW < srcW || prevOutH < srcH)
	if wasPrescaled {
		if shrink <= prescale444DisengageShrink {
			return srcW, srcH, false
		}
	} else if shrink < prescale444EngageShrink {
		return srcW, srcH, false
	}

	targetW := evenClampInt(int(math.Round(drawW)), prescale444MinSide, srcW)
	targetH := evenClampInt(int(math.Round(drawH)), prescale444MinSide, srcH)
	if targetW >= srcW && targetH >= srcH {
		return srcW, srcH, false
	}
	if wasPrescaled {
		prevShrink := math.Min(float64(prevOutW)/drawW, float64(prevOutH)/drawH)
		dw := math.Abs(float64(targetW-prevOutW)) / float64(max(prevOutW, 1))
		dh := math.Abs(float64(targetH-prevOutH)) / float64(max(prevOutH, 1))
		if prevShrink < prescale444SafetyShrink && dw < prescale444MinChangeRatio && dh < prescale444MinChangeRatio {
			return prevOutW, prevOutH, true
		}
	}
	return targetW, targetH, true
}

func (cs *controllerSession) displayScaleFactor() float64 {
	if cs == nil {
		return 1.0
	}
	if cs.displayScaleFn != nil {
		if s := cs.displayScaleFn(); s > 0 {
			return s
		}
	}
	now := time.Now()
	cs.mu.Lock()
	cached := cs.cachedDisplayScale
	cachedAt := cs.cachedDisplayScaleAt
	cs.mu.Unlock()
	if cached > 0 && now.Sub(cachedAt) < displayScaleCacheTTL {
		return cached
	}
	scale := 1.0
	if cs.app != nil {
		if win := cs.app.sessionWin.Load(); win != nil && !win.IsDestroyed() {
			if d := mygo.Screen.DisplayMatching(win.Bounds()); d.ScaleFactor > 0 {
				scale = d.ScaleFactor
			} else if d := mygo.Screen.PrimaryDisplay(); d.ScaleFactor > 0 {
				scale = d.ScaleFactor
			}
		}
	}
	if scale < 0.5 || scale > 4.0 {
		scale = 1.0
	}
	cs.mu.Lock()
	cs.cachedDisplayScale = scale
	cs.cachedDisplayScaleAt = now
	cs.mu.Unlock()
	return scale
}

func (cs *controllerSession) desired444DecoderOutputSizeLocked(srcW, srcH int, chroma444 bool) (int, int) {
	if !chroma444 || srcW <= 0 || srcH <= 0 {
		return srcW, srcH
	}
	physW := int(cs.viewportPhysW.Load())
	physH := int(cs.viewportPhysH.Load())
	fitMode := int(cs.fitModeAtomic.Load())
	outW, outH, _ := compute444PrescaleTarget(
		srcW, srcH, physW, physH,
		cs.videoDecoderOutWidth, cs.videoDecoderOutHeight,
		fitMode,
	)
	return outW, outH
}

func (cs *controllerSession) recordViewportPhysicalSize(c *ui.Context) {
	if cs == nil || c == nil {
		return
	}
	bounds := cs.screen.Bounds(c)
	if bounds.W <= 0 || bounds.H <= 0 {
		return
	}
	dpr := cs.displayScaleFactor()
	physW := max(1, int(math.Round(float64(bounds.W)*dpr)))
	physH := max(1, int(math.Round(float64(bounds.H)*dpr)))
	prevW := int(cs.viewportPhysW.Swap(int32(physW)))
	prevH := int(cs.viewportPhysH.Swap(int32(physH)))
	if prevW == physW && prevH == physH {
		return
	}
	if !cs.videoChroma444Active.Load() {
		return
	}
	cs.mu.Lock()
	running := cs.videoDecoderStarted && cs.videoDecoderChroma444
	srcW, srcH := cs.videoSettings.Width, cs.videoSettings.Height
	curOutW, curOutH := cs.videoDecoderOutWidth, cs.videoDecoderOutHeight
	nextOutW, nextOutH := cs.desired444DecoderOutputSizeLocked(srcW, srcH, true)
	cs.mu.Unlock()
	if running && (nextOutW != curOutW || nextOutH != curOutH) {
		cs.schedule444PrescaleSync()
	}
}

func (cs *controllerSession) schedule444PrescaleSync() {
	if cs == nil || cs.closed.Load() {
		return
	}
	cs.prescaleMu.Lock()
	if cs.prescaleTimer != nil {
		cs.prescaleTimer.Reset(prescale444SyncDebounce)
	} else {
		cs.prescaleTimer = time.AfterFunc(prescale444SyncDebounce, func() {
			if !cs.closed.Load() {
				go cs.syncVideoDecoder()
			}
		})
	}
	cs.prescaleMu.Unlock()
}

func (cs *controllerSession) stopPrescaleTimer() {
	if cs == nil {
		return
	}
	cs.prescaleMu.Lock()
	if cs.prescaleTimer != nil {
		cs.prescaleTimer.Stop()
		cs.prescaleTimer = nil
	}
	cs.prescaleMu.Unlock()
}

func computeActualPixelPlacement(boundsW, boundsH, dipW, dipH, panX, panY float32) (offX, offY float32) {
	if dipW <= boundsW {
		offX = (boundsW - dipW) / 2
	} else {
		p := min(max(panX, 0), 1)
		offX = -p * (dipW - boundsW)
	}
	if dipH <= boundsH {
		offY = (boundsH - dipH) / 2
	} else {
		p := min(max(panY, 0), 1)
		offY = -p * (dipH - boundsH)
	}
	return offX, offY
}

func edgePanFraction(localCoord, span float32) float32 {
	if span <= 0 {
		return 0.5
	}
	margin := span * 0.15
	usable := span - 2*margin
	if usable <= 1 {
		return min(max(localCoord/span, 0), 1)
	}
	return min(max((localCoord-margin)/usable, 0), 1)
}

func (cs *controllerSession) actualModeDipSize() (float32, float32) {
	w, h := cs.remoteFrameSize()
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	dpr := float32(cs.displayScaleFactor())
	if dpr <= 0 {
		dpr = 1
	}
	return float32(w) / dpr, float32(h) / dpr
}

func (cs *controllerSession) updateActualPanOnPointer(c *ui.Context, localX, localY float32) {
	if cs == nil || cs.fitMode != sessionFitActual || c == nil {
		return
	}
	bounds := cs.screen.Bounds(c)
	dipW, dipH := cs.actualModeDipSize()
	if bounds.W <= 0 || bounds.H <= 0 || dipW <= 0 || dipH <= 0 {
		return
	}
	changed := false
	if dipW > bounds.W {
		nextX := edgePanFraction(localX, bounds.W)
		if math.Abs(float64(nextX-cs.actualPanX)) > 0.004 {
			cs.actualPanX = nextX
			changed = true
		}
	}
	if dipH > bounds.H {
		nextY := edgePanFraction(localY, bounds.H)
		if math.Abs(float64(nextY-cs.actualPanY)) > 0.004 {
			cs.actualPanY = nextY
			changed = true
		}
	}
	if changed {
		cs.requestCursorRedraw()
	}
}

func (cs *controllerSession) renderVideoStageImage(c *ui.Context, interactive bool) {
	if cs == nil || cs.bitmap == nil {
		return
	}
	cs.recordViewportPhysicalSize(c)

	var target ui.Element
	if cs.fitMode == sessionFitActual {
		stage := ui.Box(c).Fill().Clip().Bind(&cs.screen)
		bounds := cs.screen.Bounds(c)
		dipW, dipH := cs.actualModeDipSize()
		if bounds.W > 0 && bounds.H > 0 && dipW > 0 && dipH > 0 {
			offX, offY := computeActualPixelPlacement(bounds.W, bounds.H, dipW, dipH, cs.actualPanX, cs.actualPanY)
			stage.Children(func() {
				ui.Image(c, cs.bitmap).Absolute().Left(offX).Top(offY).Size(dipW, dipH).Fit(ui.FillBox)
			})
		} else {
			stage.Children(func() {
				ui.Image(c, cs.bitmap).Fill().Fit(ui.NaturalSize)
			})
		}
		target = stage
	} else {
		target = ui.Image(c, cs.bitmap).
			Fill().
			Fit(cs.videoImageFit()).
			Bind(&cs.screen)
	}

	if interactive {
		target = target.
			Focusable().
			AutoFocus().
			TextCaret(ui.Rect{X: 0, Y: 0, W: 1, H: 16})
		if cursor, ok := cs.activePointerCursor(); ok {
			target = target.Cursor(cursor)
		}
		target.HandleInput(func(ev ui.InputEvent) bool {
			return cs.handleInput(c, ev)
		})
	}
}
