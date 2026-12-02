package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// quickConnectView implements D03: 12T 3-column Quick Guest Code Dialer with 3x3 display & 3x4 keypad.
func (a *app) quickConnectView(c *ui.Context, p palette) {
	digits := guestCodeDigits(a.guestCodeInput)
	permModes := []string{"Full Control", "View only", "Files Only"}

	ui.Row(c).Fill().Background(p.WindowBG).Children(func() {
		// LEFT / MAIN DIALER STAGE
		ui.Scroll(c).Grow(1).HeightPercent(100).Children(func() {
			ui.Column(c).WidthPercent(100).Padding(20, 22, 24, 22).Gap(14).Children(func() {
				elevatedCard(c, p, 18, 20, 14, func() {
					ui.Row(c).WidthPercent(100).Gap(10).AlignItems(ui.Center).Children(func() {
						iconWell(c, p, linkSVG, 36, true)
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							tText(c, "Connect with a remote code").FontSize(17).FontWeight(700).TextColor(p.Text)
							tText(c, "No DeskPeer account is required. The shared PC must approve the connection.").FontSize(11.5).TextColor(p.TextMuted)
						})
					})

					if a.err != "" {
						errorBanner(c, p, "Unable to connect", a.err)
					}

					// 3x3 Segmented Visual Readout (clickable/visual echo of the 9 digits)
					ui.Row(c).WidthPercent(100).Gap(10).Center().Children(func() {
						for group := range 3 {
							ui.Row(c).Gap(4).Padding(6, 8).Radius(10).Background(p.SurfaceSubtle).Border(1, p.Border).Children(func() {
								for pos := range 3 {
									idx := group*3 + pos
									ch := "•"
									fg := p.TextMuted
									cellBG := p.InputBG
									cellBorder := p.Border
									if idx < len(digits) {
										ch = string(digits[idx])
										fg = p.Accent
										cellBG = p.AccentSoft
										cellBorder = p.AccentSoftBorder
									}
									ui.Column(c).Width(28).Height(36).Radius(7).Center().Background(cellBG).Border(1, cellBorder).Children(func() {
										ui.Text(c, ch).FontSize(17).FontWeight(700).TextColor(fg)
									})
								}
							})
						}
					})

					// Keyboard-friendly text field synced with keypad
					textInputField(c, p, &a.guestCodeInput, textInputOptions{
						Label:       "Remote code",
						Placeholder: "123 456 789",
						Icon:        linkSVG,
						Height:      40,
						MaxLength:   11,
						Format:      formatGuestCodeInputWithCaret,
						Selection:   &a.guestCodeSelection,
						Autofill:    ui.AutofillOneTimeCode,
						HasError:    a.err != "",
						OnSubmit:    a.connectGuestCode,
						OnChange: func() {
							if a.err != "" {
								a.err = ""
							}
						},
					})

					// Tactile 3x4 Numeric Keypad
					keys := [][]string{
						{"1", "2", "3"},
						{"4", "5", "6"},
						{"7", "8", "9"},
						{"clear", "0", "backspace"},
					}
					ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
						for _, rowKeys := range keys {
							ui.Row(c).WidthPercent(100).Gap(6).Children(func() {
								for _, k := range rowKeys {
									key := k
									display := key
									ariaLabel := key
									switch key {
									case "clear":
										display = tr("Clear")
										ariaLabel = tr("Clear")
									case "backspace":
										display = "⌫"
										ariaLabel = tr("Backspace")
									}
									btn := ui.ButtonBase(c).
										Label(ariaLabel).
										Tooltip(ariaLabel).
										Grow(1).
										Height(40).
										Radius(9).
										Center().
										Background(p.FlatButtonBG).
										Border(1, p.Border)
									if btn.Hovered() {
										btn.Background(p.FlatButtonHoverBG)
									}
									fg := p.Text
									if key == "clear" || key == "backspace" {
										fg = p.TextMuted
									}
									btn.Children(func() {
										ui.Text(c, display).FontSize(15).FontWeight(650).TextColor(fg)
									})
									if btn.Clicked() {
										a.err = ""
										cur := guestCodeDigits(a.guestCodeInput)
										switch key {
										case "clear":
											cur = ""
										case "backspace":
											if len(cur) > 0 {
												cur = cur[:len(cur)-1]
											}
										default:
											if len(cur) < 9 {
												cur += key
											}
										}
										a.guestCodeInput = groupGuestCode(cur)
									}
								}
							})
						}
					})

					ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
						craftedSegmented(c, p, &a.quickPermissionMode, tr("Permissions"), permModes...)
						ui.Box(c).Grow(1)
						craftedSegmented(c, p, &a.transportMode, tr("Transport"), "P2P", "TURN relay")
					})

					connectLabel := "Connect"
					if a.busy {
						connectLabel = "Connecting…"
					}
					primaryButton(c, p, connectLabel, arrowRightSVG, a.busy || a.session != nil || len(digits) != 9, a.connectGuestCode).WidthPercent(100).Height(42)
				})
			})
		})

		// CENTER THIN OPTICAL SEAM (90px)
		ui.Column(c).Width(84).HeightPercent(100).Shrink(0).Padding(24, 6).Center().Children(func() {
			miniOpticalBridge(c, p, 48, "Zero-trust guest dial conduit")
		})

		// RIGHT COLUMN (340px): STUN/NAT Preflight & Recent Dial History
		ui.Column(c).
			Width(340).
			HeightPercent(100).
			Shrink(0).
			Background(p.SidebarBG).
			Border(1, p.Border).
			Children(func() {
				ui.Scroll(c).Grow(1).WidthPercent(100).Children(func() {
					ui.Column(c).WidthPercent(100).Padding(16, 14).Gap(12).Children(func() {
						elevatedCard(c, p, 12, 14, 8, func() {
							tText(c, "STUN / NAT Preflight").FontSize(11).FontWeight(700).TextColor(p.Accent)
							rttStr := tr("Checking…")
							if a.signalOnline {
								rttStr = trf("P2P Ready · %d ms", max(a.signalRTTMs, 1))
							} else if a.signalingPinged {
								rttStr = tr("Offline")
							}
							inspectorMeta(c, p, "Signaling", signalingHostLabel(a.apiClient().BaseURL()))
							inspectorMeta(c, p, "Status", rttStr)
							inspectorMeta(c, p, "Security", tr("E2EE · 3-Step Handshake"))
							ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
							tText(c, "1. Query guest code -> 2. Remote consent -> 3. DTLS-SRTP P2P").FontSize(10.5).LineHeight(1.4).TextColor(p.TextMuted)
						})

						elevatedCard(c, p, 12, 14, 8, func() {
							ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
								tText(c, "Recent Dial History").FontSize(11).FontWeight(700).TextColor(p.Text)
								ui.Box(c).Grow(1)
								if len(a.localPrefs.RecentDialCodes) > 0 {
									pillBadge(c, p, fmt.Sprintf("%d", len(a.localPrefs.RecentDialCodes)), badgeNeutral)
								}
							})
							if len(a.localPrefs.RecentDialCodes) == 0 {
								tText(c, "No recent remote codes on this device.").FontSize(10.5).TextColor(p.TextMuted)
								return
							}
							for _, item := range a.localPrefs.RecentDialCodes {
								entry := item
								btn := ui.ButtonBase(c).
									Label(formatRemoteCode(entry.Code)).
									WidthPercent(100).
									Padding(8, 10).
									Radius(8).
									Background(p.SurfaceSubtle).
									Border(1, p.Border)
								if btn.Hovered() {
									btn.Background(p.SurfaceHover)
								}
								btn.Children(func() {
									ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
										ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
											ui.Text(c, formatRemoteCode(entry.Code)).FontSize(12.5).FontWeight(700).TextColor(p.Accent)
											sub := entry.TargetName
											if sub == "" {
												sub = time.Unix(entry.LastUsedUnix, 0).Local().Format("01-02 15:04")
											}
											ui.Text(c, sub).FontSize(10).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
										})
										ui.Icon(c, chevronRightSVG).Size(14, 14).TextColor(p.TextMuted)
									})
								})
								if btn.Clicked() {
									a.guestCodeInput = formatRemoteCode(entry.Code)
									a.err = ""
								}
							}
						})
					})
				})
			})
	})
}
