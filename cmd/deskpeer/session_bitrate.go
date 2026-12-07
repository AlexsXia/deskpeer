package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/netlink"
	"syngnat.top/deskpeer/internal/protocol"
)

func (cs *controllerSession) applyVideoCodecChoice(idx int) {
	if cs == nil {
		return
	}
	choices := cs.videoCodecChoicesSnapshot()
	if len(choices) == 0 {
		return
	}
	idx = clampSegmentedIndex(idx, len(choices))
	cs.setVideoCodecIndex(idx)
	chosen := choices[idx]
	cs.preferredVideoCodec = chosen
	label := strings.ToUpper(string(chosen))
	if chosen == protocol.VideoCodecAuto {
		label = tr("Auto")
	}
	cs.status = tr("Codec: ") + label
	cs.sendVideoSettings()
	if cs.app != nil {
		codecName := string(chosen)
		cs.app.settingsCodecIdx = codecIndex(codecName)
		cs.app.accountPrefs.DefaultCodec = codecName
		cs.app.persistSettingsChange(func(next *client.AccountPreferences) {
			next.DefaultCodec = codecName
		})
	}
}

const tightTURNRelayCapKbps = 6000

func turnVideoPayloadCapKbps(relayCapKbps int) int {
	if relayCapKbps > 0 && relayCapKbps <= tightTURNRelayCapKbps {
		return relayCapKbps * 85 / 100
	}
	return relayCapKbps
}

func sessionBitrateRange(relayCapKbps, p2pMaxMbps, p2pAutoMbps int) (minMbps, maxMbps, autoMbps int) {
	if p2pMaxMbps < desktopBitrateMinMbps {
		p2pMaxMbps = desktopBitrateMaxMbps
	}
	if relayCapKbps <= 0 {
		return desktopBitrateMinMbps, p2pMaxMbps, min(p2pAutoMbps, p2pMaxMbps)
	}
	relayMaxMbps := max(1, turnVideoPayloadCapKbps(relayCapKbps)/1000)
	maxMbps = min(p2pMaxMbps, min(desktopBitrateMaxMbps, relayMaxMbps))
	if maxMbps < 1 {
		maxMbps = 1
	}
	minMbps = desktopBitrateMinMbps
	if maxMbps <= minMbps {
		minMbps = 1
	}
	autoKbps := max(1000, relayCapKbps*7/8)
	autoMbps = clampInt((autoKbps+500)/1000, minMbps, maxMbps)
	if autoMbps > p2pAutoMbps {
		autoMbps = p2pAutoMbps
	}
	return minMbps, maxMbps, autoMbps
}

func formatTURNBitrateCapLabel(relayCapKbps, maxSliderMbps int) string {
	effectiveKbps := min(relayCapKbps, maxSliderMbps*1000)
	if relayCapKbps > 0 && (relayCapKbps <= tightTURNRelayCapKbps || relayCapKbps < maxSliderMbps*1000+1000) {
		effectiveKbps = relayCapKbps
	}
	if effectiveKbps%1000 == 0 {
		return fmt.Sprintf("TURN ≤ %d Mbps", effectiveKbps/1000)
	}
	return fmt.Sprintf("TURN ≤ %.1f Mbps", float64(effectiveKbps)/1000.0)
}

func bitratePresetSteps(minMbps, maxSliderMbps int) []int {
	if maxSliderMbps < minMbps {
		return nil
	}
	var raw []int
	switch {
	case maxSliderMbps <= 4:
		for m := max(1, minMbps); m <= maxSliderMbps; m++ {
			raw = append(raw, m)
		}
	case maxSliderMbps <= 16:
		raw = []int{4, 8, maxSliderMbps}
	default:
		raw = []int{8, 24, 50, maxSliderMbps}
	}
	seen := make(map[int]bool, len(raw))
	out := make([]int, 0, len(raw))
	for _, m := range raw {
		if m < minMbps || m > maxSliderMbps || seen[m] {
			continue
		}
		seen[m] = true
		out = append(out, m)
	}
	return out
}

func (cs *controllerSession) effectiveSessionMaxBitrateKbps() int {
	if cs == nil || cs.app == nil {
		return 0
	}
	relayCapKbps := cs.activeTURNBitrateCapKbps()
	videoCapKbps := turnVideoPayloadCapKbps(relayCapKbps)
	if relayCapKbps > 0 && relayCapKbps <= desktopBitrateMinMbps*1000 {
		if cs.relayBitrateCapMbps > 0 {
			return min(cs.relayBitrateCapMbps*1000, videoCapKbps)
		}
		return 0
	}
	if cs.app.accountPrefs.BitrateCapMbps > 0 {
		kbps := cs.app.accountPrefs.BitrateCapMbps * 1000
		if videoCapKbps > 0 && kbps > videoCapKbps {
			return videoCapKbps
		}
		return kbps
	}
	return 0
}

func (cs *controllerSession) applyBitrateCapMbps(mbps int) {
	if cs == nil || cs.app == nil {
		return
	}
	a := cs.app
	relayCapKbps := cs.activeTURNBitrateCapKbps()
	minMbps, maxMbps, autoMbps := sessionBitrateRange(relayCapKbps, a.effectiveMaxBitrateMbps(), a.effectiveAutoBitrateMbps())
	a.bitrateSliderDirty = false
	lowBWRelay := relayCapKbps > 0 && relayCapKbps <= desktopBitrateMinMbps*1000
	if mbps <= 0 {
		cs.relayBitrateCapMbps = 0
		a.settingsBitrateMbps = autoMbps
		if !lowBWRelay {
			a.accountPrefs.BitrateCapMbps = 0
		}
		cs.status = trf("Bitrate: Auto (%d Mbps)", autoMbps)
		cs.sendVideoSettings()
		if !lowBWRelay {
			a.persistSettingsChange(func(next *client.AccountPreferences) {
				next.BitrateCapMbps = 0
			})
		}
		return
	}
	clamped := clampInt(mbps, minMbps, maxMbps)
	a.settingsBitrateMbps = clamped
	if lowBWRelay {
		cs.relayBitrateCapMbps = clamped
		cs.status = trf("Bitrate: %d Mbps", clamped)
		cs.sendVideoSettings()
		return
	}
	a.accountPrefs.BitrateCapMbps = clamped
	cs.status = trf("Bitrate: %d Mbps", clamped)
	cs.sendVideoSettings()
	a.persistSettingsChange(func(next *client.AccountPreferences) {
		next.BitrateCapMbps = clamped
	})
}

func (cs *controllerSession) bitrateDisplaySnapshot() (curMbps, minMbps, maxMbps, midMbps int, isAuto bool, linkLabel string) {
	minMbps = desktopBitrateMinMbps
	maxMbps = desktopBitrateMaxMbps
	midMbps = desktopBitrateAutoMbps
	curMbps = desktopBitrateAutoMbps
	isAuto = true
	if cs == nil || cs.app == nil {
		return
	}
	a := cs.app
	linkInfo := a.localLinkSnapshot()
	detectedLinkMbps := netlink.ClampLinkMbps(linkInfo.SpeedMbps)
	p2pMaxMbps := a.effectiveMaxBitrateMbps()
	p2pAutoMbps := a.effectiveAutoBitrateMbps()
	relayCapKbps := cs.activeTURNBitrateCapKbps()
	minMbps, maxMbps, midMbps = sessionBitrateRange(relayCapKbps, p2pMaxMbps, p2pAutoMbps)

	if relayCapKbps > 0 {
		lowBWRelay := relayCapKbps <= desktopBitrateMinMbps*1000
		if lowBWRelay {
			isAuto = cs.relayBitrateCapMbps <= 0 && !a.bitrateSliderDirty
			if a.bitrateSliderDirty {
				curMbps = clampInt(a.settingsBitrateMbps, minMbps, maxMbps)
			} else if cs.relayBitrateCapMbps > 0 {
				curMbps = clampInt(cs.relayBitrateCapMbps, minMbps, maxMbps)
			} else {
				curMbps = midMbps
			}
		} else {
			isAuto = a.accountPrefs.BitrateCapMbps <= 0 && !a.bitrateSliderDirty
			if a.bitrateSliderDirty {
				curMbps = clampInt(a.settingsBitrateMbps, minMbps, maxMbps)
			} else if a.accountPrefs.BitrateCapMbps <= 0 {
				curMbps = midMbps
			} else {
				curMbps = clampInt(a.accountPrefs.BitrateCapMbps, minMbps, maxMbps)
			}
		}
		linkLabel = formatTURNBitrateCapLabel(relayCapKbps, maxMbps)
		return
	}

	isAuto = a.accountPrefs.BitrateCapMbps <= 0 && !a.bitrateSliderDirty
	if !a.bitrateSliderDirty {
		curMbps = a.effectiveBitrateForPref(a.accountPrefs.BitrateCapMbps)
	} else {
		curMbps = clampInt(a.settingsBitrateMbps, minMbps, maxMbps)
	}
	linkLabel = trf("Link %s", netlink.FormatSpeed(detectedLinkMbps))
	if strings.TrimSpace(linkInfo.Interface) != "" {
		linkLabel += " · " + linkInfo.Interface
	}
	return
}

func (cs *controllerSession) renderSessionBitrateSection(c *ui.Context, p palette) {
	if cs == nil || cs.app == nil {
		return
	}
	a := cs.app
	curMbps, minMbps, maxSliderMbps, autoBitrateMbps, isAuto, linkText := cs.bitrateDisplaySnapshot()
	ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
		ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
			tText(c, "Bitrate Cap").FontSize(11).FontWeight(600).TextColor(p.TextMuted)
			ui.Box(c).Padding(2, 6).Radius(999).Background(p.NeutralBadgeBG).Border(1, p.NeutralBadgeBorder).Children(func() {
				ui.Text(c, linkText).FontSize(9.5).FontWeight(600).TextColor(p.TextMuted).SingleLine()
			})
			headerIconButton(c, p, refreshSVG, "Re-detect link bandwidth", a.refreshLocalLinkSpeedAsync)
			ui.Box(c).Grow(1)
			ui.Text(c, fmt.Sprintf("%d Mbps", curMbps)).FontSize(11.5).FontWeight(700).TextColor(p.Accent).SingleLine()
			if isAuto {
				ui.Box(c).Padding(2, 5).Radius(999).Background(p.AccentSoft).Border(1, p.AccentSoftBorder).Children(func() {
					tText(c, "Auto").FontSize(9).FontWeight(650).TextColor(p.AccentOnSurface)
				})
			}
		})

		sliderVal := float64(curMbps)
		sliderEl := ui.SliderBase(c, &sliderVal, float64(minMbps), float64(maxSliderMbps)).
			Step(1).WidthPercent(100).Height(26).PaddingX(8).Label(tr("Bitrate Cap"))
		sliderEl.Draw(func(painter *ui.Painter, rect ui.Rect) {
			trackX := rect.X + 8
			trackW := max(rect.W-16, 1)
			trackY := rect.Y + rect.H*0.5 - 3
			span := max(float64(maxSliderMbps-minMbps), 1)
			ratio := clampF32(float32((sliderVal-float64(minMbps))/span), 0, 1)
			autoRatio := clampF32(float32((float64(autoBitrateMbps)-float64(minMbps))/span), 0, 1)
			thumbX, autoX := trackX+trackW*ratio, trackX+trackW*autoRatio

			painter.Fill(ui.Rect{X: trackX, Y: trackY, W: trackW, H: 6}, p.TrackBG, 3)
			painter.Stroke(ui.Rect{X: trackX, Y: trackY, W: trackW, H: 6}, p.BorderStrong, 3, 1)
			if fillW := thumbX - trackX; fillW > 0 {
				painter.Fill(ui.Rect{X: trackX, Y: trackY, W: fillW, H: 6}, p.Accent, 3)
			}
			painter.Fill(ui.Rect{X: autoX - 1, Y: trackY - 3, W: 2, H: 12}, p.BorderStrong, 1)
			thumbBG := p.CardBG
			if p.Dark {
				thumbBG = p.FlatThumbBG
			}
			painter.Fill(ui.Rect{X: thumbX - 7, Y: rect.Y + rect.H*0.5 - 7, W: 14, H: 14}, thumbBG, 7)
			painter.Stroke(ui.Rect{X: thumbX - 7, Y: rect.Y + rect.H*0.5 - 7, W: 14, H: 14}, p.Accent, 7, 2)
		})
		if sliderEl.Changed() {
			a.settingsBitrateMbps = clampInt(int(math.Round(sliderVal)), minMbps, maxSliderMbps)
			a.bitrateSliderDirty = true
		}
		if a.bitrateSliderDirty && !sliderEl.Pressed() {
			cs.applyBitrateCapMbps(a.settingsBitrateMbps)
		}

		type bitratePreset struct {
			mbps  int
			label string
			auto  bool
		}
		rawPresets := []bitratePreset{{mbps: 0, label: tr("Auto"), auto: true}}
		for _, step := range bitratePresetSteps(minMbps, maxSliderMbps) {
			rawPresets = append(rawPresets, bitratePreset{mbps: step, label: fmt.Sprintf("%dM", step)})
		}
		ui.Row(c).WidthPercent(100).Gap(5).Children(func() {
			seen := map[int]bool{}
			for _, item := range rawPresets {
				if !item.auto && seen[item.mbps] {
					continue
				}
				if !item.auto {
					seen[item.mbps] = true
				}
				presetItem := item
				selected := (presetItem.auto && isAuto) || (!presetItem.auto && !isAuto && curMbps == presetItem.mbps)
				filterChip(c, p, presetItem.label, selected, func() {
					if presetItem.auto {
						cs.applyBitrateCapMbps(0)
					} else {
						cs.applyBitrateCapMbps(presetItem.mbps)
					}
				}).Grow(1).Padding(0, 4)
			}
		})
	})
}
