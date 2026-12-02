package main

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// cubicBezierPoint evaluates a cubic Bezier curve at parameter t in [0, 1].
func cubicBezierPoint(x0, y0, cx1, cy1, cx2, cy2, x1, y1, t float32) (float32, float32) {
	u := 1 - t
	tt := t * t
	uu := u * u
	uuu := uu * u
	ttt := tt * t
	x := uuu*x0 + 3*uu*t*cx1 + 3*u*tt*cx2 + ttt*x1
	y := uuu*y0 + 3*uu*t*cy1 + 3*u*tt*cy2 + ttt*y1
	return x, y
}

func clampF32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// opticalCorridor renders the 12T optical jumper conduit between the left device list and target stage.
func (a *app) opticalCorridor(c *ui.Context, p palette, width float32) {
	selectedIdx, hoveredIdx, totalVisible := a.corridorAnchorIndices()
	reduceMotion := c.Preferences().ReduceMotion
	turnOn := a.transportMode == 1
	rttMs := a.signalRTTMs
	online := a.signalOnline && rttMs > 0

	col := ui.Column(c).Width(width).HeightPercent(100).Shrink(0).AlignItems(ui.Center).Children(func() {
		canvasBox := ui.Box(c).WidthPercent(100).Grow(1).MinHeight(220)
		canvasBox.Draw(func(painter *ui.Painter, rect ui.Rect) {
			// Subtle optical dot-seam grid
			dotColor := ui.RGBA(246, 239, 250, 0.06)
			if !p.Dark {
				dotColor = ui.RGBA(20, 17, 23, 0.07)
			}
			for gx := rect.X + 16; gx < rect.X+rect.W-8; gx += 18 {
				for gy := rect.Y + 18; gy < rect.Y+rect.H-18; gy += 18 {
					dx := (gx - (rect.X + rect.W*0.5)) / max(rect.W*0.5, 1)
					dy := (gy - (rect.Y + rect.H*0.5)) / max(rect.H*0.5, 1)
					if dx*dx+dy*dy < 1.1 {
						painter.Fill(ui.Rect{X: gx, Y: gy, W: 1.5, H: 1.5}, dotColor, 1)
					}
				}
			}

			// Compute left & right port coordinates, clamped cleanly inside viewport bounds
			rightX := rect.X + rect.W - 8
			rightY := rect.Y + rect.H*0.44
			leftX := rect.X + 8
			anchorY := func(idx int) float32 {
				if idx < 0 || totalVisible <= 0 {
					return rect.Y + rect.H*0.46
				}
				const cardStride = float32(72)
				const headerOffset = float32(205)
				raw := rect.Y + headerOffset + float32(idx)*cardStride - a.fleetScroll.Y
				return clampF32(raw, rect.Y+42, rect.Y+rect.H-56)
			}

			wireEndColor := p.AccentTop
			if turnOn {
				wireEndColor = p.Warning
			}

			// Hover preview wire in dashed Amethyst
			if hoveredIdx >= 0 && hoveredIdx != selectedIdx {
				hy := anchorY(hoveredIdx)
				hPath := &ui.Path{}
				hPath.MoveTo(leftX, hy)
				hPath.CubeTo(leftX+rect.W*0.45, hy, rightX-rect.W*0.45, rightY+10, rightX, rightY+10)
				hPath.Dash(0, 5, 5).Cap(ui.RoundCap)
				painter.StrokePath(hPath, 1.8, ui.RGBA(p.Amethyst.R, p.Amethyst.G, p.Amethyst.B, 0.68))
				painter.Fill(ui.Rect{X: leftX - 4, Y: hy - 4, W: 8, H: 8}, p.Amethyst, 4)
			}

			// Active optical jumper wire
			sy := anchorY(selectedIdx)
			cx1 := leftX + rect.W*0.48
			cy1 := sy
			cx2 := rightX - rect.W*0.48
			cy2 := rightY

			wire := &ui.Path{}
			wire.MoveTo(leftX, sy)
			wire.CubeTo(cx1, cy1, cx2, cy2, rightX, rightY)
			wire.Cap(ui.RoundCap)

			glow := ui.RGBA(p.Accent.R, p.Accent.G, p.Accent.B, 0.18)
			if turnOn {
				glow = ui.RGBA(p.Warning.R, p.Warning.G, p.Warning.B, 0.20)
			}
			painter.StrokePath(wire, 7.5, glow)
			painter.StrokePathGradient(wire, 2.4, ui.LinearGradient{
				From:  p.Accent,
				To:    wireEndColor,
				Angle: 90,
				Oklab: true,
			})

			// Terminal port rings
			painter.Fill(ui.Rect{X: leftX - 5, Y: sy - 5, W: 10, H: 10}, p.CardBG, 5)
			painter.Stroke(ui.Rect{X: leftX - 5, Y: sy - 5, W: 10, H: 10}, p.Accent, 5, 2)
			painter.Fill(ui.Rect{X: rightX - 5, Y: rightY - 5, W: 10, H: 10}, p.CardBG, 5)
			painter.Stroke(ui.Rect{X: rightX - 5, Y: rightY - 5, W: 10, H: 10}, wireEndColor, 5, 2)

			// Traveling photons (skipped when ReduceMotion is active)
			if !reduceMotion {
				painter.AnimationFrameRate(60)
				sec := float32(painter.Now().Sub(photonEpoch).Seconds())
				for k := range 2 {
					phase := float32(math.Mod(float64(sec*0.42+float32(k)*0.5), 1.0))
					px, py := cubicBezierPoint(leftX, sy, cx1, cy1, cx2, cy2, rightX, rightY, phase)
					painter.Fill(ui.Rect{X: px - 5.5, Y: py - 5.5, W: 11, H: 11}, glow, 5.5)
					painter.Fill(ui.Rect{X: px - 2.6, Y: py - 2.6, W: 5.2, H: 5.2}, ui.Hex("#FFF7EE"), 2.6)
				}
			} else {
				px, py := cubicBezierPoint(leftX, sy, cx1, cy1, cx2, cy2, rightX, rightY, 0.5)
				painter.Fill(ui.Rect{X: px - 3, Y: py - 3, W: 6, H: 6}, p.Accent, 3)
			}
		})

		// Center telemetry badge & manual ONIE TURN switch dock
		ui.Column(c).WidthPercent(100).Padding(0, 12, 16, 12).Gap(8).AlignItems(ui.Center).Children(func() {
			var routeLabel string
			var routeBG, routeFG, routeBorder ui.Color
			switch {
			case !online:
				routeLabel = tr("Offline")
				if turnOn {
					routeLabel = tr("ONIE TURN · Offline")
				}
				routeBG = p.NeutralBadgeBG
				routeFG = p.TextMuted
				routeBorder = p.NeutralBadgeBorder
			case turnOn:
				routeLabel = fmt.Sprintf("ONIE TURN · %d ms", rttMs)
				routeBG = p.WarningSoft
				routeFG = p.Warning
				routeBorder = p.WarningBorder
			default:
				routeLabel = fmt.Sprintf("P2P · %d ms", rttMs)
				routeBG = p.SuccessSoft
				routeFG = p.Success
				routeBorder = p.SuccessBorder
			}
			ui.Row(c).Background(routeBG).Border(1, routeBorder).Radius(999).Padding(4, 10).Gap(5).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(6).Height(6).Radius(3).Background(routeFG)
				ui.Text(c, routeLabel).FontSize(10.5).FontWeight(650).TextColor(routeFG)
			})

			btn := ui.ButtonBase(c).
				Label(tr("ONIE TURN Relay")).
				WidthPercent(100).
				Padding(8, 10).
				Radius(10).
				Background(p.CardBG).
				Border(1, p.Border).
				Gap(4)
			if turnOn {
				btn.Border(1, p.WarningBorder)
			}
			btn.Children(func() {
				ui.Column(c).WidthPercent(100).Gap(3).AlignItems(ui.Center).Children(func() {
					ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "ONIE TURN").FontSize(11).FontWeight(650).TextColor(p.Text)
						ui.Box(c).Grow(1)
						stateLabel := tr("OFF · P2P")
						stateColor := p.TextMuted
						if turnOn {
							stateLabel = tr("MANUAL ON")
							stateColor = p.Warning
						}
						ui.Text(c, stateLabel).FontSize(10).FontWeight(600).TextColor(stateColor)
					})
					tText(c, "Manual relay opt-in only").FontSize(9.5).TextColor(p.TextMuted).SingleLine()
				})
			})
			if btn.Clicked() {
				if a.transportMode == 0 {
					a.transportMode = 1
					a.showToast(tr("TURN relay enabled manually for next session"), badgeAccent)
				} else {
					a.transportMode = 0
					a.showToast(tr("Switched back to P2P-first direct mode"), badgeSuccess)
				}
			}
		})
	})
	_ = col
}

var photonEpoch = time.Now()

func (a *app) corridorAnchorIndices() (selectedIdx, hoveredIdx, total int) {
	selectedIdx = -1
	hoveredIdx = -1
	filtered := a.filteredWorkbenchDevices()
	total = len(filtered)
	for i, d := range filtered {
		if d.ID == a.selected {
			selectedIdx = i
		}
		if d.ID == a.hoveredDeviceID {
			hoveredIdx = i
		}
	}
	return selectedIdx, hoveredIdx, total
}

// miniOpticalBridge renders a compact horizontal fiber bridge in inspectors and login heroes.
func miniOpticalBridge(c *ui.Context, p palette, height float32, label string) {
	box := ui.Row(c).WidthPercent(100).Height(height).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Grow(1).HeightPercent(100).Draw(func(painter *ui.Painter, rect ui.Rect) {
			y := rect.Y + rect.H*0.5
			x0 := rect.X + 8
			x1 := rect.X + rect.W - 8
			if x1 <= x0+16 {
				return
			}
			path := &ui.Path{}
			path.MoveTo(x0, y)
			path.CubeTo(x0+(x1-x0)*0.33, y-12, x0+(x1-x0)*0.67, y+12, x1, y)
			path.Cap(ui.RoundCap)
			painter.StrokePath(path, 5, ui.RGBA(p.Accent.R, p.Accent.G, p.Accent.B, 0.16))
			painter.StrokePathGradient(path, 2, ui.LinearGradient{
				From:  p.Accent,
				To:    p.Amethyst,
				Angle: 90,
				Oklab: true,
			})
			painter.Fill(ui.Rect{X: x0 - 4, Y: y - 4, W: 8, H: 8}, p.Accent, 4)
			painter.Fill(ui.Rect{X: x1 - 4, Y: y - 4, W: 8, H: 8}, p.Amethyst, 4)
			if !painter.Preferences().ReduceMotion {
				painter.AnimationFrameRate(60)
				t := float32(math.Mod(painter.Now().Sub(photonEpoch).Seconds()*0.48, 1.0))
				px, py := cubicBezierPoint(x0, y, x0+(x1-x0)*0.33, y-12, x0+(x1-x0)*0.67, y+12, x1, y, t)
				painter.Fill(ui.Rect{X: px - 2.5, Y: py - 2.5, W: 5, H: 5}, ui.Hex("#FFF7EE"), 2.5)
			}
		})
	})
	if label != "" {
		box.Tooltip(tr(label))
	}
}

// circularProgressRing renders a trimmed circular progress arc with center readout.
func circularProgressRing(c *ui.Context, p palette, size float32, progress float32, ringColor ui.Color, centerText, subText string) {
	circularProgressRingStyled(c, p, size, progress, ringColor, p.FlatTrackBG, p.Text, p.TextMuted, centerText, subText)
}

func circularProgressRingStyled(c *ui.Context, _ palette, size float32, progress float32, ringColor, trackColor, textColor, subColor ui.Color, centerText, subText string) {
	progress = clampF32(progress, 0, 1)
	col := ui.Column(c).Width(size).Height(size).Shrink(0).Center().Gap(1).Draw(func(painter *ui.Painter, rect ui.Rect) {
		cx := rect.X + rect.W*0.5
		cy := rect.Y + rect.H*0.5
		r := min(rect.W, rect.H)*0.5 - 6
		if r <= 4 {
			return
		}
		track := &ui.Path{}
		track.Circle(cx, cy, r)
		painter.StrokePath(track, 5, trackColor)

		if progress > 0.001 {
			arc := &ui.Path{}
			arc.Circle(cx, cy, r)
			arc.Trim(0, progress).Cap(ui.RoundCap)
			painter.StrokePath(arc, 5.5, ringColor)
		}
	})
	col.Children(func() {
		ui.Text(c, centerText).FontSize(size * 0.21).FontWeight(700).TextColor(textColor)
		if subText != "" {
			tText(c, subText).FontSize(max(9.5, size*0.095)).TextColor(subColor)
		}
	})
}
