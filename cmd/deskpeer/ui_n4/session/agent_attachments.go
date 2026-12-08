package session

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func renderAgentUserAttachments(c *ui.Context, tok styles.Tokens, atts []uibridge.AgentAttachmentState) {
	if len(atts) == 0 {
		return
	}
	ui.Row(c).WidthPercent(100).Gap(6).Wrap().Children(func() {
		for _, item := range atts {
			att := item
			iconName := icons.File
			if att.IsImage {
				iconName = icons.FileImage
			}
			label := att.Name
			if sz := uibridge.FormatCompactFileSize(att.Size); sz != "" {
				label = fmt.Sprintf("%s · %s", att.Name, sz)
			}
			ui.Row(c).Key("uatt-"+att.ID).Padding(4, 8).Gap(5).Radius(styles.RadiusPill).
				Background(tok.ColorStageRaised).Border(1, tok.ColorStageBorder).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons.SVG(iconName)).Size(12, 12).TextColor(tok.ColorStageText)
				ui.Text(c, label).FontSize(styles.TextXS).TextColor(tok.ColorStageText).SingleLine().TruncateMiddle().MaxWidth(220)
			})
		}
	})
}

func renderAgentPendingAttachmentsStrip(
	c *ui.Context,
	tok styles.Tokens,
	atts []uibridge.AgentAttachmentState,
	act uibridge.SessionActions,
	reduceMotion bool,
) {
	if len(atts) == 0 {
		return
	}
	aAct := act.Agent
	ui.ScrollHorizontal(c).WidthPercent(100).Height(34).Scrollbars(false).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Height(34).Children(func() {
			for _, item := range atts {
				att := item
				renderAgentPendingAttachmentChip(c, tok, att, act, aAct, reduceMotion)
			}
		})
	})
}

func renderAgentPendingAttachmentChip(
	c *ui.Context,
	tok styles.Tokens,
	att uibridge.AgentAttachmentState,
	act uibridge.SessionActions,
	aAct uibridge.AgentSessionActions,
	reduceMotion bool,
) {
	iconName := icons.File
	if att.IsImage {
		iconName = icons.FileImage
	}
	statusSuffix := ""
	labelColor := tok.ColorTextPrimary
	if att.ErrorText != "" {
		statusSuffix = " · " + act.Translate("Failed")
		labelColor = tok.ColorDanger
	} else if att.Uploading {
		pct := int(att.Progress * 100)
		if pct > 99 {
			pct = 99
		}
		statusSuffix = fmt.Sprintf(" · %d%%", pct)
		labelColor = tok.ColorTextSecondary
	} else if sz := uibridge.FormatCompactFileSize(att.Size); sz != "" {
		statusSuffix = " · " + sz
	}

	chip := ui.Row(c).Key("patt-"+att.ID).Height(28).Padding(0, 6, 0, 10).Gap(6).
		Radius(styles.RadiusPill).AlignItems(ui.Center).Shrink(0)
	styles.ApplySurface(chip, tok, styles.SurfaceGroove, false, false).Children(func() {
		ui.Icon(c, icons.SVG(iconName)).Size(13, 13).TextColor(labelColor)
		ui.Text(c, att.Name+statusSuffix).FontSize(styles.TextXS).TextColor(labelColor).SingleLine().TruncateMiddle().MaxWidth(200)
		kit.IconKeycap(c, tok, icons.Close, act.Translate("Remove attachment"), 20, true, false, reduceMotion, func() {
			aAct.RemoveAttachment(att.ID)
		})
	})
}

func hasReadyOrUploadingAttachments(atts []uibridge.AgentAttachmentState) (hasReady, hasUploading bool) {
	for _, att := range atts {
		if att.Uploading {
			hasUploading = true
		}
		if att.Ready && att.ErrorText == "" {
			hasReady = true
		}
	}
	return hasReady, hasUploading
}

func renderAgentAssistantErrorBanner(
	c *ui.Context,
	tok styles.Tokens,
	msg uibridge.AgentChatMessageState,
	act uibridge.SessionActions,
	reduceMotion bool,
) {
	if strings.TrimSpace(msg.ErrorText) == "" {
		return
	}
	aAct := act.Agent
	kit.Banner(c, tok, icons.Alert, act.Translate("Agent CLI error"), msg.ErrorText, styles.ToneDanger, func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			kit.KeycapButton(c, tok, act.Translate("Copy"), kit.ButtonOpts{
				Icon:         icons.Copy,
				Height:       26,
				ReduceMotion: reduceMotion,
			}, func() { aAct.CopyText(msg.ErrorText) })
			if !msg.Streaming {
				kit.PrimaryButton(c, tok, act.Translate("Retry"), kit.ButtonOpts{
					Icon:         icons.Refresh,
					Height:       26,
					ReduceMotion: reduceMotion,
				}, func() { aAct.RetryMessage(msg.ID) })
			}
		})
	})
}
