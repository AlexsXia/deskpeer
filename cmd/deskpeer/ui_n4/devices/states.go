package devices

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func renderEmptyState(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	hasFilters := strings.TrimSpace(st.DeviceQuery) != "" || st.StatusFilter != 0
	if st.TotalDeviceCount > 0 && hasFilters {
		kit.EmptyStateCard(
			c, tok,
			icons.Search,
			act.Translate("No matching devices"),
			act.Translate("Try clearing the search query or switching back to all devices."),
			act.Translate("Clear filters"),
			reduceMotion,
			func() {
				act.SetDeviceQuery("")
				act.SetStatusFilter(0)
			},
		)
		return
	}

	kit.EmptyStateCard(
		c, tok,
		icons.Monitor,
		act.Translate("No devices registered yet"),
		act.Translate("Sign in with the same account on another computer, or use Remote code to connect right away."),
		act.Translate("Refresh devices"),
		reduceMotion,
		act.RefreshDevices,
	)
}

func renderDeleteConfirmModal(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	targetID := strings.TrimSpace(st.Connect.ConfirmDeleteID)
	if targetID == "" {
		return
	}
	targetName := targetID
	for _, d := range st.Devices {
		if d.ID == targetID {
			targetName = d.Name
			break
		}
	}

	kit.ModalOverlay(c, tok, act.Translate("Confirm device removal"), true, act.CancelDeleteDevice, func() {
		ui.Box(c).Width(440).MaxWidthPercent(92).Children(func() {
			kit.HeroCard(c, tok, 22, 24, 14, func() {
				ui.Row(c).WidthPercent(100).Gap(10).AlignItems(ui.Center).Children(func() {
					kit.StatusPill(c, tok, act.Translate("Destructive action"), styles.ToneDanger, true)
					ui.Box(c).Grow(1)
					kit.IconKeycap(c, tok, icons.Close, act.Translate("Close"), 28, true, false, reduceMotion, act.CancelDeleteDevice)
				})
				ui.Text(c, fmt.Sprintf("%s %s?", act.Translate("Remove device"), targetName)).
					FontSize(styles.TextLG).FontWeight(700).TextColor(tok.ColorTextPrimary)
				ui.Text(c, act.Translate("This device will be unlinked from your account. You can re-add it anytime by signing in again on that machine.")).
					FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary).LineHeight(1.45)

				ui.Row(c).WidthPercent(100).Gap(8).Justify(ui.End).Children(func() {
					kit.KeycapButton(c, tok, act.Translate("Cancel"), kit.ButtonOpts{Height: 36, ReduceMotion: reduceMotion}, act.CancelDeleteDevice)
					kit.DangerButton(c, tok, act.Translate("Confirm remove"), true, kit.ButtonOpts{
						Icon:         icons.Trash,
						Height:       36,
						ReduceMotion: reduceMotion,
					}, func() {
						act.ConfirmDeleteDevice(targetID)
					})
				})
			})
		})
	})
}
