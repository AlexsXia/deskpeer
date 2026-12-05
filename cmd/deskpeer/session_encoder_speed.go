package main

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/protocol"
)

var desktopEncoderSpeedChoices = []string{
	"",
	protocol.EncoderSpeedQuality,
	protocol.EncoderSpeedBalanced,
	protocol.EncoderSpeedFast,
}

func desktopEncoderSpeedIndex(speed string) int {
	norm := protocol.NormalizeEncoderSpeed(speed)
	for i, candidate := range desktopEncoderSpeedChoices {
		if candidate == norm {
			return i
		}
	}
	return 0
}

func desktopEncoderSpeedLabel(speed string) string {
	switch protocol.NormalizeEncoderSpeed(speed) {
	case protocol.EncoderSpeedQuality:
		return tr("Quality")
	case protocol.EncoderSpeedBalanced:
		return tr("Balanced")
	case protocol.EncoderSpeedFast:
		return tr("Smooth")
	default:
		return tr("Auto")
	}
}

func desktopEncoderSpeedOptionLabels() []string {
	out := make([]string, len(desktopEncoderSpeedChoices))
	for i, choice := range desktopEncoderSpeedChoices {
		out[i] = desktopEncoderSpeedLabel(choice)
	}
	return out
}

func (cs *controllerSession) activeEncoderSpeedLabel() string {
	if cs == nil {
		return ""
	}
	cs.mu.Lock()
	active := protocol.NormalizeEncoderSpeed(cs.videoSettings.EncoderSpeedActive)
	cs.mu.Unlock()
	if active == "" {
		return ""
	}
	return desktopEncoderSpeedLabel(active)
}

func (cs *controllerSession) applyEncoderSpeedChoice(idx int) {
	if cs == nil {
		return
	}
	idx = clampSegmentedIndex(idx, len(desktopEncoderSpeedChoices))
	chosen := desktopEncoderSpeedChoices[idx]
	if cs.encoderSpeed == chosen {
		return
	}
	cs.encoderSpeed = chosen
	cs.status = tr("Encoder speed: ") + desktopEncoderSpeedLabel(chosen)
	cs.sendVideoSettings()
	if cs.app != nil {
		cs.app.localPrefs.EncoderSpeed = chosen
		_ = saveLocalPrefs(cs.app.localPrefs)
	}
}

func (cs *controllerSession) renderSessionEncoderSpeedSection(c *ui.Context, p palette) {
	if cs == nil {
		return
	}
	ui.Column(c).WidthPercent(100).Gap(4).Children(func() {
		ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
			tText(c, "Encoder speed").FontSize(11).FontWeight(600).TextColor(p.TextMuted)
			ui.Box(c).Grow(1)
			if cs.encoderSpeed == "" {
				if active := cs.activeEncoderSpeedLabel(); active != "" {
					ui.Box(c).Padding(2, 6).Radius(999).Background(p.AccentSoft).Border(1, p.AccentSoftBorder).Children(func() {
						ui.Text(c, tr("Auto")+" · "+active).FontSize(9.5).FontWeight(600).TextColor(p.AccentOnSurface).SingleLine()
					})
				}
			}
		})
		selectedIdx := desktopEncoderSpeedIndex(cs.encoderSpeed)
		seg := ui.Segmented(c, &selectedIdx, desktopEncoderSpeedOptionLabels()...).
			Label(tr("Encoder speed")).
			Tooltip(tr("Auto picks by the remote computer's CPU and steps down if encoding can't keep up."))
		if seg.Changed() {
			cs.applyEncoderSpeedChoice(selectedIdx)
		}
		tText(c, "Auto picks by the remote computer's CPU and steps down if encoding can't keep up.").
			FontSize(10.5).TextColor(p.TextMuted)
	})
}
