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

func (cs *controllerSession) applyBitrateCapMbps(mbps int) {
	if cs == nil || cs.app == nil {
		return
	}
	a := cs.app
	maxMbps := a.effectiveMaxBitrateMbps()
	autoMbps := a.effectiveAutoBitrateMbps()
	a.bitrateSliderDirty = false
	if mbps <= 0 {
		a.settingsBitrateMbps = autoMbps
		a.accountPrefs.BitrateCapMbps = 0
		cs.status = trf("Bitrate: Auto (%d Mbps)", autoMbps)
		cs.sendVideoSettings()
		a.persistSettingsChange(func(next *client.AccountPreferences) {
			next.BitrateCapMbps = 0
		})
		return
	}
	clamped := clampInt(mbps, desktopBitrateMinMbps, maxMbps)
	a.settingsBitrateMbps = clamped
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
	maxMbps = a.effectiveMaxBitrateMbps()
	midMbps = a.effectiveAutoBitrateMbps()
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
		rawPresets := []bitratePreset{
			{mbps: 0, label: tr("Auto"), auto: true},
			{mbps: min(maxSliderMbps, 8), label: "8M"},
			{mbps: min(maxSliderMbps, 24), label: "24M"},
			{mbps: min(maxSliderMbps, 50), label: "50M"},
			{mbps: maxSliderMbps, label: fmt.Sprintf("%dM", maxSliderMbps)},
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
