package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/protocol"
)

type sessionStageStatus struct {
	Visible       bool
	TargetName    string
	ForceRelay    bool
	TransportTag  string
	TransportTone badgeTone
	StatusTone    badgeTone
	Title         string
	Detail        string
	Warning       string
	PathLabel     string
	ShowProgress  bool
	ActionLabel   string
}

func buildSessionStageStatus(cs *controllerSession, appStatus, appErr string) sessionStageStatus {
	if cs != nil && (cs.firstFrameReady.Load() || cs.isHeadlessReady() || cs.isAgentReady() || cs.isFilesReady()) {
		return sessionStageStatus{Visible: false}
	}

	out := sessionStageStatus{
		Visible:       true,
		TargetName:    tr("Remote Desktop"),
		TransportTag:  "P2P",
		TransportTone: badgeNeutral,
		StatusTone:    badgeAccent,
		ShowProgress:  true,
		ActionLabel:   "Cancel connection",
	}

	if cs == nil {
		title := strings.TrimSpace(appStatus)
		if title == "" {
			title = tr("Connecting…")
		} else {
			title = tr(title)
		}
		out.Title = title
		out.Detail = tr("Preparing secure end-to-end connection…")
		if errText := strings.TrimSpace(appErr); errText != "" {
			out.Warning = errText
			out.StatusTone = badgeDanger
			out.ShowProgress = false
			out.ActionLabel = "Close window"
		}
		return out
	}

	if name := strings.TrimSpace(cs.targetName); name != "" {
		out.TargetName = name
	}
	if cs.forceRelay || cs.videoRelayActive.Load() {
		out.ForceRelay = true
		out.TransportTag = "TURN"
		out.TransportTone = badgeAccent
	}
	cs.mu.Lock()
	pathLabel := strings.TrimSpace(cs.pathLabel)
	cs.mu.Unlock()
	out.PathLabel = pathLabel

	warnCode, remoteWarning := cs.activeRemoteWarning()
	out.Warning = strings.TrimSpace(remoteWarning)

	rawStatus := strings.TrimSpace(cs.status)
	switch rawStatus {
	case "", "Negotiating…":
		out.Title = tr("Negotiating…")
		out.Detail = tr("Negotiating peer-to-peer network path and DTLS-SRTP media channel…")
	case "Waiting for remote approval…":
		out.Title = tr("Waiting for remote approval…")
		out.Detail = tr("Confirm the request on the remote computer. The screen will appear automatically once approved.")
	case "Negotiating unattended access…":
		out.Title = tr("Negotiating unattended access…")
		out.Detail = tr("Verifying encrypted unattended PIN and establishing the session…")
	case "Connecting directly…":
		out.Title = tr("Connecting directly…")
		out.Detail = tr("Trusted same-account session detected. Connecting without manual approval…")
	case "Accepted":
		out.Title = tr("Request accepted")
		out.Detail = tr("Building encrypted WebRTC media path…")
	case "Exchanging ICE candidates…":
		out.Title = tr("Exchanging ICE candidates…")
		out.Detail = tr("Negotiating peer-to-peer network path and DTLS-SRTP media channel…")
	case "Connecting media…":
		out.Title = tr("Connecting media…")
		out.Detail = tr("Establishing encrypted media stream…")
	case "Connected; waiting for screen…":
		out.Title = tr("Connected — waiting for first video frame…")
		out.Detail = tr("Encrypted channel is ready. Waiting for the remote host to send the screen.")
		out.StatusTone = badgeSuccess
	case "Connection lost", "Closed by peer":
		out.Title = tr(rawStatus)
		out.Detail = tr("The remote session has ended.")
		out.StatusTone = badgeDanger
		out.ShowProgress = false
		out.ActionLabel = "Close window"
	default:
		lower := strings.ToLower(rawStatus)
		isErrorStatus := strings.HasPrefix(rawStatus, tr("Remote error: ")) ||
			strings.HasPrefix(rawStatus, tr("Error: ")) ||
			strings.HasPrefix(rawStatus, tr("Declined: ")) ||
			strings.HasPrefix(lower, "remote error:") ||
			strings.HasPrefix(lower, "error:") ||
			strings.HasPrefix(lower, "declined:")
		if isErrorStatus {
			out.Title = rawStatus
			out.Detail = tr("The remote session has ended.")
			out.StatusTone = badgeDanger
			out.ShowProgress = false
			out.ActionLabel = "Close window"
		} else if cs.mediaConnected.Load() {
			out.Title = tr(rawStatus)
			if cs.isAgentMode() {
				out.Detail = tr("Encrypted channel is ready. Loading remote Agent CLI workspace…")
			} else if cs.isShellMode() || cs.isHeadlessMode() {
				out.Detail = tr("Encrypted channel is ready. Starting remote shell…")
			} else if cs.isFilesMode() {
				out.Detail = tr("Encrypted channel is ready. Loading remote file system…")
			} else {
				out.Detail = tr("Encrypted channel is ready. Waiting for the remote host to send the screen.")
			}
			out.StatusTone = badgeSuccess
		} else {
			out.Title = tr(rawStatus)
			if cs.isAgentMode() {
				out.Detail = tr("Establishing encrypted Agent CLI session…")
			} else if cs.isShellMode() {
				out.Detail = tr("Establishing encrypted Remote Shell session…")
			} else if cs.isFilesMode() {
				out.Detail = tr("Establishing encrypted File Transfer session…")
			} else {
				out.Detail = tr("Waiting for the remote screen to render…")
			}
		}
	}

	if out.Warning != "" && out.StatusTone != badgeDanger && warnCode != protocol.ErrorCodeDesktopUnavailable {
		out.StatusTone = badgeDanger
		out.ShowProgress = false
	}

	return out
}

func renderSessionStageOverlay(c *ui.Context, p palette, st sessionStageStatus, onAction func(), onRetryTURN func()) {
	if !st.Visible {
		return
	}
	dotColor := p.Accent
	switch st.StatusTone {
	case badgeSuccess:
		dotColor = p.Success
	case badgeDanger:
		dotColor = p.Danger
	case badgeNeutral:
		dotColor = p.TextMuted
	}
	ui.Column(c).
		Absolute().
		Top(0).
		Right(0).
		Bottom(0).
		Left(0).
		Center().
		Padding(24, 24).
		Background(ui.RGBA(9, 11, 14, 0.88)).
		Children(func() {
			card := ui.Column(c).
				Width(440).
				MaxWidthPercent(92).
				Background(p.CardBG).
				Border(1, p.Border).
				Radius(16).
				Padding(22, 24).
				Gap(14).
				Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.48))
			card.InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.05))
			card.Children(func() {
				ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Box(c).Width(10).Height(10).Radius(5).Background(dotColor).Shrink(0)
					ui.Text(c, st.TargetName).FontSize(14.5).FontWeight(600).TextColor(p.Text).Grow(1).Shrink(1).MinWidth(0)
					rawPillBadge(c, p, st.TransportTag, st.TransportTone)
				})
				ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
					ui.Text(c, st.Title).FontSize(16.5).FontWeight(600).LineHeight(1.35).TextColor(p.Text)
					if st.Detail != "" {
						ui.Text(c, st.Detail).FontSize(12.5).LineHeight(1.45).TextColor(p.TextMuted)
					}
				})
				if st.ShowProgress {
					ui.Progress(c, -1).WidthPercent(100).Height(4).Label(st.Title)
				}
				if st.PathLabel != "" {
					ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
						tText(c, "Network path").FontSize(11.5).TextColor(p.TextMuted)
						ui.Text(c, st.PathLabel).FontSize(11.5).FontWeight(500).TextColor(p.Text)
					})
				}
				if st.Warning != "" {
					ui.Row(c).
						WidthPercent(100).
						Padding(10, 12).
						Gap(8).
						Radius(10).
						AlignItems(ui.Center).
						Background(p.DangerSoft).
						Border(1, p.DangerBorder).
						Children(func() {
							ui.Icon(c, alertSVG).Size(15, 15).TextColor(p.Danger).Shrink(0)
							ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
								ui.Text(c, st.Warning).FontSize(12).LineHeight(1.4).TextColor(p.Danger)
							})
						})
				}
				if onAction != nil || (!st.ForceRelay && onRetryTURN != nil) {
					ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Padding(4, 0, 0, 0).Children(func() {
						ui.Box(c).Grow(1)
						if !st.ForceRelay && onRetryTURN != nil {
							primaryButton(c, p, "Retry via TURN", nil, false, onRetryTURN)
						}
						if onAction != nil {
							secondaryButton(c, p, st.ActionLabel, nil, false, onAction)
						}
					})
				}
			})
		})
}
