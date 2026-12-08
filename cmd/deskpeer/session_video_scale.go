package main

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	// Engage FFmpeg background Lanczos downscaling (4:2:0 and 4:4:4) before
	// MyGo's synchronous main-thread halveInto() threshold (shrink >= 2.0).
	prescaleEngageShrink    = 1.95
	prescaleDisengageShrink = 1.75
	prescaleSafetyShrink    = 1.90
	prescaleMinChangeRatio  = 0.12
	prescaleMinSide         = 64
	prescaleSyncDebounce    = 350 * time.Millisecond
	displayScaleCacheTTL    = 500 * time.Millisecond
	videoDrawIdleTimeout    = 250 * time.Millisecond
	actualEdgePanBand       = 0.10
	actualEdgePanMaxStep    = 0.04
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

// computePrescaleTarget decides whether decoded video (both 4:2:0 NV12 and
// 4:4:4 RGBA, hardware or software) should pre-scale inside FFmpeg
// (flags=lanczos) to avoid MyGo's main-thread CPU halveInto() stall when
// physical shrink approaches 2.0x. Hysteresis prevents rapid FFmpeg restarts
// during interactive window resizing.
func computePrescaleTarget(srcW, srcH, physW, physH, prevOutW, prevOutH, fitMode int) (outW, outH int, prescaled bool) {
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
		if shrink <= prescaleDisengageShrink {
			return srcW, srcH, false
		}
	} else if shrink < prescaleEngageShrink {
		return srcW, srcH, false
	}

	targetW := evenClampInt(int(math.Round(drawW)), prescaleMinSide, srcW)
	targetH := evenClampInt(int(math.Round(drawH)), prescaleMinSide, srcH)
	if targetW >= srcW && targetH >= srcH {
		return srcW, srcH, false
	}
	if wasPrescaled {
		prevShrink := math.Min(float64(prevOutW)/drawW, float64(prevOutH)/drawH)
		dw := math.Abs(float64(targetW-prevOutW)) / float64(max(prevOutW, 1))
		dh := math.Abs(float64(targetH-prevOutH)) / float64(max(prevOutH, 1))
		if prevShrink < prescaleSafetyShrink && dw < prescaleMinChangeRatio && dh < prescaleMinChangeRatio {
			return prevOutW, prevOutH, true
		}
	}
	return targetW, targetH, true
}

func compute444PrescaleTarget(srcW, srcH, physW, physH, prevOutW, prevOutH, fitMode int) (outW, outH int, prescaled bool) {
	return computePrescaleTarget(srcW, srcH, physW, physH, prevOutW, prevOutH, fitMode)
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
	if bits := cs.painterScaleBits.Load(); bits != 0 {
		if s := float64(math.Float32frombits(bits)); s >= 0.5 && s <= 4.0 {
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

func (cs *controllerSession) desiredDecoderOutputSizeLocked(srcW, srcH int) (int, int) {
	if srcW <= 0 || srcH <= 0 {
		return srcW, srcH
	}
	physW := int(cs.viewportPhysW.Load())
	physH := int(cs.viewportPhysH.Load())
	fitMode := int(cs.fitModeAtomic.Load())
	outW, outH, _ := computePrescaleTarget(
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
	cs.recordViewportPhysicalSizeDims(bounds.W, bounds.H)
}

func (cs *controllerSession) recordViewportPhysicalSizeDims(boundsW, boundsH float32) {
	if cs == nil || boundsW <= 0 || boundsH <= 0 {
		return
	}
	dpr := cs.displayScaleFactor()
	physW := max(1, int(math.Round(float64(boundsW)*dpr)))
	physH := max(1, int(math.Round(float64(boundsH)*dpr)))
	prevW := int(cs.viewportPhysW.Swap(int32(physW)))
	prevH := int(cs.viewportPhysH.Swap(int32(physH)))
	if prevW == physW && prevH == physH {
		return
	}
	cs.mu.Lock()
	running := cs.videoDecoderStarted
	srcW, srcH := cs.videoSettings.Width, cs.videoSettings.Height
	curOutW, curOutH := cs.videoDecoderOutWidth, cs.videoDecoderOutHeight
	nextOutW, nextOutH := cs.desiredDecoderOutputSizeLocked(srcW, srcH)
	cs.mu.Unlock()
	if running && (nextOutW != curOutW || nextOutH != curOutH) {
		cs.schedulePrescaleSync()
	}
}

func (cs *controllerSession) schedulePrescaleSync() {
	if cs == nil || cs.closed.Load() {
		return
	}
	cs.prescaleMu.Lock()
	if cs.prescaleTimer != nil {
		cs.prescaleTimer.Reset(prescaleSyncDebounce)
	} else {
		cs.prescaleTimer = time.AfterFunc(prescaleSyncDebounce, func() {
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
	return computeActualPixelPlacementSnapped(boundsW, boundsH, dipW, dipH, panX, panY, 1.0)
}

func computeActualPixelPlacementSnapped(boundsW, boundsH, dipW, dipH, panX, panY float32, dpr float64) (offX, offY float32) {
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
	if dpr > 0 {
		offX = float32(math.Round(float64(offX)*dpr) / dpr)
		offY = float32(math.Round(float64(offY)*dpr) / dpr)
	}
	return offX, offY
}

// edgePanStep applies a calm outer 10% edge-pan band for 1:1 Actual mode,
// keeping the center 80% of the viewport completely rock-solid for aiming and
// clicking without viewport drift.
func edgePanStep(currentPan, localCoord, span float32) float32 {
	pan := min(max(currentPan, 0), 1)
	if span <= 0 {
		return pan
	}
	band := span * actualEdgePanBand
	if band <= 0 {
		return pan
	}
	if localCoord < band {
		depth := min(max((band-localCoord)/band, 0), 1)
		return max(0, pan-actualEdgePanMaxStep*depth)
	}
	if localCoord > span-band {
		depth := min(max((localCoord-(span-band))/band, 0), 1)
		return min(1, pan+actualEdgePanMaxStep*depth)
	}
	return pan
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
		nextX := edgePanStep(cs.actualPanX, localX, bounds.W)
		if math.Abs(float64(nextX-cs.actualPanX)) > 0.0005 {
			cs.actualPanX = nextX
			changed = true
		}
	}
	if dipH > bounds.H {
		nextY := edgePanStep(cs.actualPanY, localY, bounds.H)
		if math.Abs(float64(nextY-cs.actualPanY)) > 0.0005 {
			cs.actualPanY = nextY
			changed = true
		}
	}
	if changed && !cs.videoDrawActive.Load() {
		cs.requestCursorRedraw()
	}
}

func (cs *controllerSession) drawVideoStage(p *ui.Painter, r ui.Rect) {
	if cs == nil || p == nil {
		return
	}
	if s := p.Scale(); s >= 0.5 && s <= 4.0 {
		cs.painterScaleBits.Store(math.Float32bits(s))
	}
	cs.recordViewportPhysicalSizeDims(r.W, r.H)
	cs.commitPendingVideoFrame()

	now := p.Now()
	curCount := cs.renderedFrameCount.Load()
	curPanX, curPanY := cs.actualPanX, cs.actualPanY
	if curCount != cs.videoDrawLastCount ||
		(cs.fitMode == sessionFitActual && (curPanX != cs.videoDrawLastPanX || curPanY != cs.videoDrawLastPanY)) {
		cs.videoDrawLastCount = curCount
		cs.videoDrawLastPanX = curPanX
		cs.videoDrawLastPanY = curPanY
		cs.videoDrawLastActiveAt = now
	}
	hasPending := cs.hasPendingVideoFrame()
	if hasPending {
		cs.videoDrawLastActiveAt = now
	}

	if cs.bitmap != nil && r.W > 0 && r.H > 0 {
		switch cs.fitMode {
		case sessionFitActual:
			dipW, dipH := cs.actualModeDipSize()
			if dipW > 0 && dipH > 0 {
				offX, offY := computeActualPixelPlacementSnapped(r.W, r.H, dipW, dipH, cs.actualPanX, cs.actualPanY, cs.displayScaleFactor())
				p.Clip(r, 0, func() {
					p.Image(cs.bitmap, ui.Rect{X: r.X + offX, Y: r.Y + offY, W: dipW, H: dipH}, ui.FillBox)
				})
			} else {
				p.Image(cs.bitmap, r, ui.NaturalSize)
			}
		case sessionFitFill:
			p.Image(cs.bitmap, r, ui.FillBox)
		default:
			p.Image(cs.bitmap, r, ui.Contain)
		}
	}

	active := hasPending || (!cs.videoDrawLastActiveAt.IsZero() && now.Sub(cs.videoDrawLastActiveAt) < videoDrawIdleTimeout)
	if active {
		cs.videoDrawActive.Store(true)
		p.AnimationFrame()
		return
	}
	cs.videoDrawActive.Store(false)
	// Store-load barrier against stageVideoFrame: if a frame was staged right
	// before clearing videoDrawActive, re-arm immediately so no wakeup is lost.
	if cs.hasPendingVideoFrame() {
		cs.videoDrawActive.Store(true)
		cs.videoDrawLastActiveAt = now
		p.AnimationFrame()
	}
}

func (cs *controllerSession) renderVideoStageImage(c *ui.Context, interactive bool) {
	if cs == nil || cs.bitmap == nil {
		return
	}
	cs.recordViewportPhysicalSize(c)

	target := ui.Box(c).Fill().Bind(&cs.screen).Draw(func(p *ui.Painter, r ui.Rect) {
		cs.drawVideoStage(p, r)
	})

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
