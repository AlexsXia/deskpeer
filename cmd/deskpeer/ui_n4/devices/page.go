package devices

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/motion"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// Render draws the My Devices primary view (D01 Carousel / D02 List Inspector / D11 Empty & Confirm)
// directly on the N4 ceramic canvas plus its floating BottomDock.
func Render(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	ui.Column(c).WidthPercent(100).Grow(1).MinHeight(0).Children(func() {
		modeKey := fmt.Sprintf("devices-mode-%d-%v", st.DevicesMode, len(st.Devices) == 0)
		body := ui.Column(c).WidthPercent(100).Grow(1).MinHeight(0)
		motion.ApplyPageTransition(body, modeKey, reduceMotion).Children(func() {
			if len(st.Devices) == 0 {
				renderEmptyState(c, tok, st, act, reduceMotion)
			} else if st.DevicesMode == uibridge.DevicesViewList {
				renderListView(c, tok, st, act, reduceMotion)
			} else {
				renderCarouselView(c, tok, st, act, reduceMotion)
			}
		})

		renderBottomUtilityDock(c, tok, st, act, reduceMotion)
	})

	kit.OverlayHost(c, func() {
		renderDeleteConfirmModal(c, tok, st, act, reduceMotion)
	})
}

func renderBottomUtilityDock(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	kit.BottomDock(c, tok, 1160, func() {
		modeIdx := 0
		if st.DevicesMode == uibridge.DevicesViewList {
			modeIdx = 1
		}
		kit.SegmentedGroove(c, tok, []kit.SegmentItem{
			{Label: act.Translate("Carousel view"), Icon: icons.GridCarousel},
			{Label: act.Translate("List inspector"), Icon: icons.ListInspector},
		}, modeIdx, false, false, reduceMotion, func(i int) {
			if i == 1 {
				act.SetDevicesViewMode(uibridge.DevicesViewList)
			} else {
				act.SetDevicesViewMode(uibridge.DevicesViewCarousel)
			}
		})

		kit.VerticalDivider(c, tok, 20)

		kit.SegmentedGroove(c, tok, []kit.SegmentItem{
			{Label: act.Translate("All")},
			{Label: act.Translate("Online")},
			{Label: act.Translate("Favorites")},
		}, st.StatusFilter, false, false, reduceMotion, act.SetStatusFilter)

		ui.Box(c).Grow(1)

		telText := fmt.Sprintf("%d/%d %s", st.OnlineDeviceCount, st.TotalDeviceCount, act.Translate("online"))
		tone := styles.ToneNeutral
		if st.Signal.Online {
			tone = styles.ToneSuccess
		}
		kit.StatusPill(c, tok, telText, tone, true)

		kit.KeycapButton(c, tok, act.Translate("Refresh"), kit.ButtonOpts{
			Icon:         icons.Refresh,
			Height:       34,
			ReduceMotion: reduceMotion,
		}, act.RefreshDevices)
	})
}

func activeDeviceIndex(devs []uibridge.DeviceSummary, selectedID string) int {
	for i, d := range devs {
		if d.ID == selectedID {
			return i
		}
	}
	return 0
}

func displayPlatform(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	case "android":
		return "Android"
	case "ios":
		return "iOS"
	default:
		if p == "" {
			return "Desktop"
		}
		return p
	}
}

func platformIcon(p string) icons.Name {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "darwin":
		return icons.Laptop
	case "android", "ios":
		return icons.Smartphone
	case "linux":
		return icons.Server
	default:
		return icons.Monitor
	}
}

func formatPlatformSpec(dev uibridge.DeviceSummary) string {
	parts := []string{displayPlatform(dev.Platform)}
	if c := strings.ToUpper(strings.TrimSpace(dev.PreferredCodec)); c != "" {
		parts = append(parts, c)
	}
	if dev.LastIP != "" {
		parts = append(parts, dev.LastIP)
	}
	return strings.Join(parts, " · ")
}

func displayAuthPolicy(policy string, act uibridge.Actions) string {
	switch strings.ToLower(strings.TrimSpace(policy)) {
	case "unattended":
		return act.Translate("Unattended")
	case "trusted":
		return act.Translate("Trusted")
	default:
		return act.Translate("Approval")
	}
}

func nonEmpty(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}

func isAndroidDevice(dev uibridge.DeviceSummary) bool {
	return strings.EqualFold(strings.TrimSpace(dev.Platform), "android")
}

func androidHostModeBadge(dev uibridge.DeviceSummary, act uibridge.Actions) (string, styles.Tone, bool) {
	if !isAndroidDevice(dev) {
		return "", styles.ToneNeutral, false
	}
	switch strings.ToLower(strings.TrimSpace(dev.HostMode)) {
	case "privileged":
		return act.Translate("Privileged"), styles.ToneAccent, true
	case "rootless":
		return act.Translate("Rootless"), styles.ToneNeutral, true
	default:
		return "", styles.ToneNeutral, false
	}
}

func deviceSessionModeOptions(dev uibridge.DeviceSummary, act uibridge.Actions) ([]kit.SegmentItem, []int) {
	if isAndroidDevice(dev) {
		items := []kit.SegmentItem{
			{Label: act.Translate("Remote Control"), Icon: icons.Smartphone},
		}
		kinds := []int{0}
		if dev.ShellSupported {
			items = append(items, kit.SegmentItem{Label: act.Translate("Remote Shell"), Icon: icons.Terminal})
			kinds = append(kinds, 2)
		}
		items = append(items, kit.SegmentItem{Label: act.Translate("File Transfer"), Icon: icons.Folder})
		kinds = append(kinds, 3)
		return items, kinds
	}
	return []kit.SegmentItem{
		{Label: act.Translate("Remote Desktop"), Icon: icons.Monitor},
		{Label: act.Translate("Agent CLI"), Icon: icons.Cpu},
		{Label: act.Translate("Remote Shell"), Icon: icons.Terminal},
		{Label: act.Translate("File Transfer"), Icon: icons.Folder},
	}, []int{0, 1, 2, 3}
}

func effectiveDeviceSessionKind(dev uibridge.DeviceSummary, selected int) int {
	if !isAndroidDevice(dev) {
		return selected
	}
	if selected == 1 {
		return 0
	}
	if selected == 2 && !dev.ShellSupported {
		return 0
	}
	return selected
}

func renderDeviceSessionModeGroove(c *ui.Context, tok styles.Tokens, dev uibridge.DeviceSummary, selectedKind int, act uibridge.Actions, reduceMotion bool) {
	items, kinds := deviceSessionModeOptions(dev, act)
	effective := effectiveDeviceSessionKind(dev, selectedKind)
	activeIdx := 0
	for i, k := range kinds {
		if k == effective {
			activeIdx = i
			break
		}
	}
	kit.SegmentedGroove(c, tok, items, activeIdx, true, false, reduceMotion, func(idx int) {
		if idx >= 0 && idx < len(kinds) {
			act.SetSessionKind(kinds[idx])
		}
	})
}
