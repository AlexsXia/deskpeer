package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/clipboard"
	"syngnat.top/deskpeer/internal/guestcode"
)

func (a *app) watchGuestShare() {
	var last guestcode.State
	var lastActive bool
	for {
		state, err := guestcode.Load(managedAgentGuestCodePath())
		if err != nil {
			state = guestcode.State{}
		}
		active := !state.Expired(time.Now())
		if state != last || active != lastActive {
			last = state
			lastActive = active
			a.update(func() {
				a.guestShare = state
				if !active {
					a.guestCodeCopied = ""
					a.guestCodeCopySeq++
				}
			})
		}
		time.Sleep(2 * time.Second)
	}
}

func (a *app) guestShareCard(c *ui.Context, p palette) {
	state := a.guestShare
	active := state.Code != "" && !state.Expired(time.Now())
	elevatedCard(c, p, 14, 18, 8, func() {
		ui.Row(c).WidthPercent(100).Gap(12).AlignItems(ui.Center).Children(func() {
			iconWell(c, p, linkSVG, 34, active)
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				tText(c, "Share this PC").FontSize(13.5).FontWeight(600).TextColor(p.Text)
				if active {
					tText(c, "On another device, open Remote code and enter this temporary code.").FontSize(11.5).LineHeight(1.4).TextColor(p.TextMuted)
				} else if state.Code != "" {
					tText(c, "Remote code expired. DeskPeer will refresh a new code automatically.").FontSize(11.5).LineHeight(1.4).TextColor(p.TextMuted)
				} else {
					tText(c, "DeskPeer is preparing this PC for remote sharing...").FontSize(11.5).LineHeight(1.4).TextColor(p.TextMuted)
				}
			})
			if active {
				ui.Column(c).Gap(2).AlignItems(ui.End).Children(func() {
					tText(c, formatRemoteCode(state.Code)).FontSize(20).FontWeight(700).TextColor(p.Text)
					tText(c, trf("Expires at %s", time.Unix(state.ExpiresAt, 0).Local().Format("15:04"))).FontSize(10.5).TextColor(p.TextMuted)
				})
				label := "Copy code"
				icon := copySVG
				if a.guestCodeCopied == state.Code {
					label = "Copied"
					icon = checkSVG
				}
				secondaryButton(c, p, label, icon, false, func() {
					if err := clipboard.New().Write(clipboard.KindText, []byte(state.Code)); err != nil {
						a.update(func() {
							a.guestCodeCopied = ""
							a.guestCodeCopySeq++
							a.status = tr("Copy failed")
						})
						return
					}
					a.guestCodeCopySeq++
					seq := a.guestCodeCopySeq
					a.update(func() {
						a.guestCodeCopied = state.Code
						a.status = tr("Remote code copied")
					})
					go func() {
						time.Sleep(2 * time.Second)
						a.update(func() {
							if a.guestCodeCopySeq == seq {
								a.guestCodeCopied = ""
							}
						})
					}()
				}).Height(30)
			}
		})
	})
}

func guestCodeDigits(raw string) string {
	var digits strings.Builder
	for _, r := range raw {
		if r < '0' || r > '9' {
			continue
		}
		digits.WriteRune(r)
		if digits.Len() == 9 {
			break
		}
	}
	return digits.String()
}

func groupGuestCode(digits string) string {
	switch len(digits) {
	case 0:
		return ""
	case 1, 2, 3:
		return digits
	case 4, 5, 6:
		return digits[:3] + " " + digits[3:]
	default:
		return digits[:3] + " " + digits[3:6] + " " + digits[6:]
	}
}

func formatGuestCodeInput(raw string) string {
	return groupGuestCode(guestCodeDigits(raw))
}

func formatGuestCodeInputWithCaret(raw string, caret int) (string, int) {
	formatted := formatGuestCodeInput(raw)
	runes := []rune(raw)
	caret = min(max(caret, 0), len(runes))
	digitsBeforeCaret := 0
	for _, r := range runes[:caret] {
		if r >= '0' && r <= '9' {
			digitsBeforeCaret++
		}
	}
	if digitsBeforeCaret == 0 {
		return formatted, 0
	}
	digitsSeen := 0
	for i, r := range []rune(formatted) {
		if r < '0' || r > '9' {
			continue
		}
		digitsSeen++
		if digitsSeen == digitsBeforeCaret {
			return formatted, i + 1
		}
	}
	return formatted, len([]rune(formatted))
}

func formatRemoteCode(code string) string {
	digits := guestCodeDigits(code)
	if len(digits) != 9 {
		return strings.TrimSpace(code)
	}
	return groupGuestCode(digits)
}
