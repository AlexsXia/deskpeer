package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/clipboard"
	"syngnat.top/deskpeer/internal/input"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
)

const maxRTTHistoryPoints = 60

func (cs *controllerSession) telemetryLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	prevRenderedFrames := cs.renderedFrameCount.Load()
	prevRoundedRTT := -1
	for {
		select {
		case <-cs.done:
			return
		case now := <-ticker.C:
			if cs.closed.Load() || cs.peer == nil {
				return
			}
			snap := cs.peer.CollectTelemetry()
			measuredFPS := false
			fps := 0
			cs.telemetryMu.Lock()
			if !cs.prevSampleAt.IsZero() && snap.BytesReceived >= cs.prevBytes {
				dt := now.Sub(cs.prevSampleAt).Seconds()
				if dt > 0 {
					cs.bitrateMbps = float64(snap.BytesReceived-cs.prevBytes) * 8.0 / dt / 1_000_000.0
				}
			}
			if cs.firstFrameReady.Load() && !cs.prevSampleAt.IsZero() {
				curFrames := cs.renderedFrameCount.Load()
				deltaFrames := int(curFrames - prevRenderedFrames)
				prevRenderedFrames = curFrames
				fps = computeStreamFPS(deltaFrames, now.Sub(cs.prevSampleAt))
				measuredFPS = true
			}
			cs.prevBytes = snap.BytesReceived
			cs.prevSampleAt = now
			cs.telemetry = snap
			if snap.RTTMs > 0 {
				cs.measuredRTTMicros.Store(int64(snap.RTTMs * 1000))
				cs.rttHistory = append(cs.rttHistory, snap.RTTMs)
				if len(cs.rttHistory) > maxRTTHistoryPoints {
					cs.rttHistory = cs.rttHistory[len(cs.rttHistory)-maxRTTHistoryPoints:]
				}
			}
			open := cs.diagnosticsOpen.Load()
			cs.telemetryMu.Unlock()
			cs.telemetryVersion.Add(1)

			fpsChanged := false
			statusText := ""
			if measuredFPS {
				prevMeasured := cs.hasMeasuredFPS.Swap(true)
				prevFPS := cs.renderedFPS.Swap(int32(fps))
				fpsChanged = !prevMeasured || int(prevFPS) != fps
				if fps == 0 {
					lastAt := cs.lastRenderedFrameAt.Load()
					if lastAt > 0 && now.Sub(time.Unix(0, lastAt)) >= 2*time.Second {
						cs.mu.Lock()
						codec := cs.activeVideoCodec
						width, height := cs.videoSettings.Width, cs.videoSettings.Height
						cs.mu.Unlock()
						if codec != protocol.VideoCodecAuto && width > 0 && height > 0 {
							statusText = fmt.Sprintf("%s stream: 0 fps · %dx%d", strings.ToUpper(string(codec)), width, height)
						}
					}
				}
			}
			curRoundedRTT := -1
			if snap.RTTMs > 0 {
				curRoundedRTT = int(math.Round(snap.RTTMs))
			}
			rttChanged := (cs.isAgentMode() || cs.isHeadlessMode() || cs.isShellMode() || cs.isFilesMode()) && curRoundedRTT > 0 && curRoundedRTT != prevRoundedRTT
			if curRoundedRTT > 0 {
				prevRoundedRTT = curRoundedRTT
			}
			if statusText != "" {
				cs.updateSessionUI(func() {
					if cs.app != nil && cs.app.hasSession(cs) {
						cs.status = statusText
					}
				})
			} else if cs.isActiveTab() && (open || fpsChanged || rttChanged) {
				cs.updateSessionUI(func() {})
			}
		}
	}
}

func (cs *controllerSession) telemetrySnapshot() (session.TelemetrySnapshot, []float64, float64) {
	cs.telemetryMu.Lock()
	defer cs.telemetryMu.Unlock()
	hist := make([]float64, len(cs.rttHistory))
	copy(hist, cs.rttHistory)
	return cs.telemetry, hist, cs.bitrateMbps
}

func (cs *controllerSession) showSessionToast(msg string, tone badgeTone) {
	msg = strings.TrimSpace(msg)
	if cs == nil || msg == "" {
		return
	}
	cs.updateSessionUI(func() {
		cs.sessionToastSeq++
		seq := cs.sessionToastSeq
		cs.sessionToastText = msg
		cs.sessionToastTone = tone
		go func() {
			time.Sleep(3200 * time.Millisecond)
			cs.updateSessionUI(func() {
				if cs.sessionToastSeq == seq {
					cs.sessionToastText = ""
				}
			})
		}()
	})
}

func (cs *controllerSession) sendCtrlAltDel() {
	if cs == nil {
		return
	}
	seq := []struct {
		action string
		key    string
		code   uint32
	}{
		{"down", "control", uint32(ui.CodeControlLeft)},
		{"down", "alt", uint32(ui.CodeAltLeft)},
		{"down", "delete", uint32(ui.CodeDelete)},
		{"up", "delete", uint32(ui.CodeDelete)},
		{"up", "alt", uint32(ui.CodeAltLeft)},
		{"up", "control", uint32(ui.CodeControlLeft)},
	}
	for _, ev := range seq {
		cs.sendInput(input.Event{
			Type:   "key",
			Action: ev.action,
			Key:    ev.key,
			Code:   ev.code,
		})
	}
	cs.showSessionToast(tr("Sent Ctrl+Alt+Del"), badgeAccent)
}

func (cs *controllerSession) activeVideoCodecLabel() string {
	if cs == nil {
		return "—"
	}
	cs.mu.Lock()
	codec := cs.activeVideoCodec
	cs.mu.Unlock()
	if codec == "" || codec == protocol.VideoCodecAuto {
		codec = cs.currentVideoCodecPreference()
	}
	label := strings.ToUpper(string(codec))
	if label == "" {
		return "—"
	}
	if cs.videoChroma444Active.Load() {
		label += " 4:4:4"
	}
	return label
}

func (cs *controllerSession) diagnosticsMarkdownReport() string {
	snap, _, mbps := cs.telemetrySnapshot()
	codecLabel := cs.activeVideoCodecLabel()
	lossPct := 0.0
	totalPkts := float64(snap.PacketsReceived) + float64(snap.PacketsLost)
	if totalPkts > 0 {
		lossPct = float64(snap.PacketsLost) * 100.0 / totalPkts
	}
	mode := "P2P Direct"
	if cs.forceRelay || snap.RelayActive {
		mode = "TURN Relay"
	}
	targetName := cs.targetName
	if targetName == "" {
		targetName = cs.targetID
	}
	fp := client.FormatPublicKeyFingerprint(cs.targetPublicKey)

	var b strings.Builder
	b.WriteString("# DeskPeer Session Diagnostics\n\n")
	b.WriteString(fmt.Sprintf("- **Session ID**: `%s`\n", cs.id))
	b.WriteString(fmt.Sprintf("- **Target**: %s (`%s`, `%s`)\n", targetName, cs.targetID, cs.targetPlatform))
	b.WriteString(fmt.Sprintf("- **Remote Ed25519 Fingerprint**: `%s`\n", fp))
	b.WriteString(fmt.Sprintf("- **Transport**: %s\n", mode))
	b.WriteString(fmt.Sprintf("- **Active Codec**: `%s`\n", codecLabel))
	b.WriteString(fmt.Sprintf("- **RTT / Jitter / Loss**: %.1f ms / %.2f ms / %.2f%%\n", snap.RTTMs, snap.JitterMs, lossPct))
	b.WriteString(fmt.Sprintf("- **Inbound Video Bitrate**: %.2f Mbps\n", mbps))
	if cs.hasMeasuredFPS.Load() {
		presFPS := max(0, int(cs.renderedFPS.Load()))
		decFPS := max(0, int(cs.decodedFPS.Load()))
		if decFPS > 0 {
			b.WriteString(fmt.Sprintf("- **Video FPS (Presented / Decoded)**: %d / %d fps\n", presFPS, decFPS))
		} else {
			b.WriteString(fmt.Sprintf("- **Video FPS**: %d fps\n", presFPS))
		}
	}
	if scalePct := int(cs.lastRenderScalePct.Load()); scalePct > 0 {
		b.WriteString(fmt.Sprintf("- **Display Scale**: %d%%\n", scalePct))
	}
	if hint := cs.clarityDiagnosticHint(int(cs.lastRenderScalePct.Load())); hint != "" {
		b.WriteString(fmt.Sprintf("- **Clarity Hint**: %s\n", hint))
	}
	if snap.LocalCandidate != "" || snap.RemoteCandidate != "" {
		b.WriteString(fmt.Sprintf("- **Selected ICE Pair**: `%s` <-> `%s`\n", snap.LocalCandidate, snap.RemoteCandidate))
	}
	if snap.TURNRelayBytes > 0 {
		b.WriteString(fmt.Sprintf("- **TURN Relay Bytes**: %d\n", snap.TURNRelayBytes))
	}
	b.WriteString(fmt.Sprintf("- **Generated At**: %s\n", time.Now().Format(time.RFC3339)))
	return b.String()
}

// renderScaleSnapshot computes the live physical viewport scale percentage and
// drawn physical pixel dimensions for the active video frame, accounting for
// HiDPI / Retina display backing scale factor (DPR).
func (cs *controllerSession) renderScaleSnapshot(c *ui.Context) (pct, drawW, drawH int) {
	if cs == nil || cs.bitmap == nil || c == nil {
		return 0, 0, 0
	}
	bounds := cs.screen.Bounds(c)
	w, h := cs.remoteFrameSize()
	if bounds.W <= 0 || bounds.H <= 0 || w <= 0 || h <= 0 {
		return 0, 0, 0
	}
	if cs.fitMode == sessionFitActual {
		cs.lastRenderScalePct.Store(100)
		return 100, w, h
	}
	dpr := cs.displayScaleFactor()
	physW := float64(bounds.W) * dpr
	physH := float64(bounds.H) * dpr
	scaleX := physW / float64(w)
	scaleY := physH / float64(h)
	scale := math.Min(scaleX, scaleY)
	pct = max(1, int(math.Round(scale*100)))
	if cs.fitMode == sessionFitFill {
		drawW = max(1, int(math.Round(physW)))
		drawH = max(1, int(math.Round(physH)))
	} else {
		drawW = max(1, int(math.Round(float64(w)*scale)))
		drawH = max(1, int(math.Round(float64(h)*scale)))
	}
	cs.lastRenderScalePct.Store(int32(pct))
	return pct, drawW, drawH
}

func formatRenderScaleLabel(pct, drawW, drawH int) string {
	if pct <= 0 {
		return "—"
	}
	if drawW > 0 && drawH > 0 {
		return fmt.Sprintf("%d%% (%dx%d)", pct, drawW, drawH)
	}
	return fmt.Sprintf("%d%%", pct)
}

func (cs *controllerSession) clarityDiagnosticHint(scalePct int) string {
	if cs == nil {
		return ""
	}
	narrowTURN := cs.sharpTextDisabledForRelay()
	return clarityDiagnosticHintForState(narrowTURN, cs.activeTURNBitrateCapKbps(), scalePct)
}

func clarityDiagnosticHintForState(narrowTURN bool, relayCapKbps, scalePct int) string {
	scaledDown := scalePct > 0 && scalePct < 95
	if narrowTURN {
		capMbps := float64(relayCapKbps) / 1000.0
		if scaledDown {
			if capMbps > 0 {
				return fmt.Sprintf(tr("TURN relay (%.1f Mbps cap, 4:4:4 off) and %d%% window scale reduce text sharpness. Switch to P2P or maximize."), capMbps, scalePct)
			}
			return fmt.Sprintf(tr("TURN relay (4:4:4 off) and %d%% window scale reduce text sharpness. Switch to P2P or maximize."), scalePct)
		}
		if capMbps > 0 {
			return fmt.Sprintf(tr("TURN relay caps bandwidth at %.1f Mbps and disables 4:4:4. Switch to P2P in Settings for sharper text."), capMbps)
		}
		return tr("TURN relay limits bandwidth and disables 4:4:4. Switch to P2P in Settings for sharper text.")
	}
	if scaledDown {
		return fmt.Sprintf(tr("Window scaled to %d%% — maximize or enter fullscreen for 1:1 sharpness."), scalePct)
	}
	return ""
}

// diagnosticsDrawer renders D11: collapsible 368px live WebRTC telemetry, 60s RTT sparkline, fingerprint & export.
func (cs *controllerSession) diagnosticsDrawer(c *ui.Context, p palette) {
	if cs == nil || !cs.diagnosticsOpen.Load() {
		return
	}
	snap, hist, mbps := cs.telemetrySnapshot()
	scalePct, drawW, drawH := cs.renderScaleSnapshot(c)
	scaleLabel := formatRenderScaleLabel(scalePct, drawW, drawH)
	clarityHint := cs.clarityDiagnosticHint(scalePct)
	lossPct := 0.0
	if total := float64(snap.PacketsReceived) + float64(snap.PacketsLost); total > 0 {
		lossPct = float64(snap.PacketsLost) * 100.0 / total
	}
	fp := client.FormatPublicKeyFingerprint(cs.targetPublicKey)

	ui.Column(c).
		Width(368).
		HeightPercent(100).
		Shrink(0).
		Background(p.SidebarBG).
		Border(1, p.Border).
		Padding(14, 14).
		Gap(10).
		Children(func() {
			ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
				tText(c, "Diagnostics / PIN").FontSize(13).FontWeight(700).TextColor(p.Text)
				ui.Box(c).Grow(1)
				if snap.RelayActive || cs.forceRelay {
					pillBadge(c, p, "TURN Relay", badgeNeutral)
				} else {
					pillBadge(c, p, "P2P Direct", badgeSuccess)
				}
			})
			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

			ui.Scroll(c).Grow(1).WidthPercent(100).Children(func() {
				ui.Column(c).WidthPercent(100).Gap(10).Children(func() {
					// 2x2 Metrics Grid
					ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
						diagMetricCard(c, p, "RTT", fmt.Sprintf("%.1f ms", snap.RTTMs), p.Accent)
						diagMetricCard(c, p, "Jitter", fmt.Sprintf("%.2f ms", snap.JitterMs), p.Text)
					})
					ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
						diagMetricCard(c, p, "Packet Loss", fmt.Sprintf("%.2f%%", lossPct), p.Text)
						diagMetricCard(c, p, "Bitrate", fmt.Sprintf("%.1f Mbps", mbps), p.Success)
					})

					// 60s Live RTT Sparkline
					elevatedCard(c, p, 10, 12, 6, func() {
						tText(c, "Live 60s RTT Sparkline").FontSize(10.5).FontWeight(700).TextColor(p.TextMuted)
						ui.Box(c).WidthPercent(100).Height(72).Radius(8).Background(p.SurfaceSubtle).Border(1, p.Border).Draw(func(painter *ui.Painter, rect ui.Rect) {
							if len(hist) < 2 {
								return
							}
							maxV := 20.0
							for _, v := range hist {
								if v > maxV {
									maxV = v
								}
							}
							pts := make([][2]float32, 0, len(hist))
							padX := float32(6)
							padY := float32(8)
							w := max(rect.W-padX*2, 1)
							h := max(rect.H-padY*2, 1)
							for i, v := range hist {
								x := rect.X + padX + float32(i)*w/float32(max(len(hist)-1, 1))
								y := rect.Y + rect.H - padY - float32(v/maxV)*h
								pts = append(pts, [2]float32{x, y})
							}
							painter.StrokePolyline(pts, 2.0, p.Accent)
						})
					})

					// Selected ICE Pair & Crypto Fingerprint
					elevatedCard(c, p, 10, 12, 6, func() {
						tText(c, "Security & ICE").FontSize(10.5).FontWeight(700).TextColor(p.TextMuted)
						inspectorMeta(c, p, "Decoder", cs.decoderModeDiagnostic())
						inspectorMeta(c, p, "Display scale", scaleLabel)
						inspectorMeta(c, p, "Fingerprint", "Ed25519 "+fp)
						if snap.LocalCandidate != "" {
							inspectorMeta(c, p, "Local ICE", snap.LocalCandidate)
						}
						if snap.RemoteCandidate != "" {
							inspectorMeta(c, p, "Remote ICE", snap.RemoteCandidate)
						}
						if snap.TURNRelayBytes > 0 {
							inspectorMeta(c, p, "TURN Bytes", fmt.Sprintf("%d B", snap.TURNRelayBytes))
						}
					})
					if clarityHint != "" {
						elevatedCard(c, p, 10, 12, 4, func() {
							tText(c, "Clarity hint").FontSize(10.5).FontWeight(700).TextColor(p.Warning)
							ui.Text(c, clarityHint).FontSize(11).LineHeight(1.4).TextColor(p.TextMuted)
						})
					}
				})
			})

			primaryButton(c, p, "Export Markdown Diagnostics", copySVG, false, func() {
				report := cs.diagnosticsMarkdownReport()
				if err := clipboard.New().Write(clipboard.KindText, []byte(report)); err != nil {
					cs.showSessionToast(tr("Copy failed"), badgeDanger)
					return
				}
				cs.showSessionToast(tr("Diagnostics copied to clipboard"), badgeSuccess)
			}).WidthPercent(100).Height(34)
		})
}

func diagMetricCard(c *ui.Context, p palette, label, value string, fg ui.Color) {
	ui.Column(c).Grow(1).Padding(9, 10).Radius(9).Background(p.CardBG).Border(1, p.Border).Gap(2).Children(func() {
		ui.Text(c, label).FontSize(10).TextColor(p.TextMuted)
		ui.Text(c, value).FontSize(14).FontWeight(700).TextColor(fg)
	})
}
