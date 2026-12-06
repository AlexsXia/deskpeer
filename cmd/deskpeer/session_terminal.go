package main

import (
	"encoding/json"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/clipboard"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/terminal"
)

type sessionTerminalState struct {
	headless       atomic.Bool
	ready          atomic.Bool
	openSent       atomic.Bool
	refreshPending atomic.Bool

	mu       sync.Mutex
	screen   *terminal.Screen
	shell    string
	draft    string
	exited   bool
	exitCode int
	errText  string
}

func newSessionTerminalState() *sessionTerminalState {
	return &sessionTerminalState{
		screen: terminal.NewScreen(protocol.TerminalDefaultCols, protocol.TerminalDefaultRows),
	}
}

func (cs *controllerSession) ensureTerminalState() *sessionTerminalState {
	if cs == nil {
		return nil
	}
	if cs.term == nil {
		cs.term = newSessionTerminalState()
	}
	return cs.term
}

func (cs *controllerSession) isHeadlessMode() bool {
	return cs != nil && cs.term != nil && cs.term.headless.Load()
}

func (cs *controllerSession) isHeadlessReady() bool {
	return cs != nil && cs.term != nil && cs.term.headless.Load() && cs.term.ready.Load()
}

func (cs *controllerSession) enableHeadlessMode(shellHint string) {
	ts := cs.ensureTerminalState()
	if ts == nil {
		return
	}
	ts.headless.Store(true)
	if strings.TrimSpace(shellHint) != "" {
		ts.mu.Lock()
		if ts.shell == "" {
			ts.shell = strings.TrimSpace(shellHint)
		}
		ts.mu.Unlock()
	}
	cs.openRemoteTerminal()
}

func (cs *controllerSession) setupOfferVideoCodecs(agentCodecs []protocol.VideoCodec) bool {
	if cs.isHeadlessMode() || cs.isAgentMode() {
		return true
	}
	cs.agentVideoCodecs = append([]protocol.VideoCodec(nil), agentCodecs...)
	negotiated := protocol.VideoCodecNegotiationOrder(desktopVideoCodecs(), agentCodecs)
	if len(negotiated) > 0 {
		added := make([]protocol.VideoCodec, 0, len(negotiated))
		for _, codec := range negotiated {
			if err := cs.peer.AddVideoReceiver(codec); err != nil {
				log.Printf("session %s add %s video receiver: %v", cs.id, codec, err)
				continue
			}
			added = append(added, codec)
		}
		negotiated = added
	}
	if len(negotiated) == 0 {
		cs.failActiveSession(tr("No common RTP video codec. Update DeskPeer on both devices."), "Session failed")
		return false
	}
	cs.mu.Lock()
	cs.videoCodecChoices = append([]protocol.VideoCodec{protocol.VideoCodecAuto}, negotiated...)
	cs.videoCodecIndex = 0
	cs.mu.Unlock()
	cs.updateSessionUI(func() {
		cs.setVideoCodecIndex(0)
	})
	return true
}

func (cs *controllerSession) bindTerminalChannel() {
	cs.bindAgentChannel()
	if cs == nil || cs.channels.Terminal == nil {
		return
	}
	dc := cs.channels.Terminal
	dc.OnOpen(func() {
		if cs.isHeadlessMode() {
			cs.openRemoteTerminal()
		}
	})
	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		cs.handleTerminalMessage(msg.Data)
	})
}

func (cs *controllerSession) handleTerminalModeControl(message protocol.ControlMessage) {
	if message.Enabled != nil && *message.Enabled {
		cs.enableHeadlessMode(message.Message)
		cs.updateSessionUI(func() {
			if cs.status == "" || strings.Contains(cs.status, "waiting for screen") {
				cs.status = tr("CLI Terminal")
			}
		})
	}
}

func (cs *controllerSession) sendTerminalMsg(msg protocol.TerminalMessage) {
	if cs == nil || cs.channels.Terminal == nil || cs.channels.Terminal.ReadyState() != webrtc.DataChannelStateOpen {
		return
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		return
	}
	_ = cs.channels.Terminal.SendText(string(raw))
}

func (cs *controllerSession) openRemoteTerminal() {
	ts := cs.ensureTerminalState()
	if ts == nil || cs.channels.Terminal == nil || cs.channels.Terminal.ReadyState() != webrtc.DataChannelStateOpen {
		return
	}
	if !ts.openSent.CompareAndSwap(false, true) {
		return
	}
	ts.mu.Lock()
	ts.exited = false
	ts.errText = ""
	ts.mu.Unlock()
	cs.sendTerminalMsg(protocol.TerminalMessage{
		Type: protocol.TerminalMsgOpen,
		Cols: protocol.TerminalDefaultCols,
		Rows: protocol.TerminalDefaultRows,
	})
}

func (cs *controllerSession) restartRemoteTerminal() {
	ts := cs.ensureTerminalState()
	if ts == nil {
		return
	}
	ts.openSent.Store(false)
	cs.openRemoteTerminal()
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) scheduleTerminalUIRefresh() {
	ts := cs.ensureTerminalState()
	if ts == nil {
		return
	}
	if !ts.refreshPending.CompareAndSwap(false, true) {
		return
	}
	time.AfterFunc(33*time.Millisecond, func() {
		ts.refreshPending.Store(false)
		if cs.closed.Load() {
			return
		}
		cs.updateSessionUI(func() {})
	})
}

func (cs *controllerSession) handleTerminalMessage(raw []byte) {
	ts := cs.ensureTerminalState()
	if ts == nil {
		return
	}
	var msg protocol.TerminalMessage
	if err := json.Unmarshal(raw, &msg); err != nil {
		return
	}
	switch msg.Type {
	case protocol.TerminalMsgReady:
		ts.headless.Store(true)
		ts.ready.Store(true)
		ts.mu.Lock()
		ts.shell = msg.Shell
		ts.exited = false
		ts.errText = ""
		ts.mu.Unlock()
		shellBase := filepath.Base(strings.TrimSpace(msg.Shell))
		cs.updateSessionUI(func() {
			if shellBase != "" && shellBase != "." {
				cs.status = "CLI · " + shellBase
			} else {
				cs.status = tr("CLI Terminal")
			}
		})
	case protocol.TerminalMsgOutput:
		data, err := protocol.DecodeTerminalData(msg.Data)
		if err != nil || len(data) == 0 {
			return
		}
		ts.headless.Store(true)
		ts.ready.Store(true)
		ts.screen.Write(data)
		cs.scheduleTerminalUIRefresh()
	case protocol.TerminalMsgExit:
		ts.mu.Lock()
		ts.exited = true
		ts.exitCode = msg.Code
		ts.mu.Unlock()
		ts.openSent.Store(false)
		ts.screen.Write([]byte(fmt.Sprintf("\r\n[%s: %d]\r\n", tr("Shell exited"), msg.Code)))
		cs.updateSessionUI(func() {})
	case protocol.TerminalMsgError:
		ts.mu.Lock()
		ts.errText = msg.Error
		ts.mu.Unlock()
		ts.ready.Store(true)
		cs.updateSessionUI(func() {})
	}
}

func (cs *controllerSession) sendTerminalBytes(raw []byte) {
	if cs == nil || len(raw) == 0 {
		return
	}
	cs.sendTerminalMsg(protocol.TerminalMessage{
		Type: protocol.TerminalMsgInput,
		Data: protocol.EncodeTerminalData(raw),
	})
}

var terminalSpecialKeySeq = map[string]string{
	"esc": "\x1b", "tab": "\t", "ctrl+c": "\x03", "ctrl+d": "\x04", "ctrl+l": "\x0c",
	"up": "\x1b[A", "down": "\x1b[B", "left": "\x1b[D", "right": "\x1b[C", "enter": "\r",
}

func (cs *controllerSession) sendTerminalSpecialKey(key string) {
	if seq, ok := terminalSpecialKeySeq[key]; ok {
		cs.sendTerminalBytes([]byte(seq))
	}
}

func (cs *controllerSession) submitTerminalDraft() {
	ts := cs.ensureTerminalState()
	if ts == nil {
		return
	}
	ts.mu.Lock()
	cmd := ts.draft
	ts.draft = ""
	ts.mu.Unlock()
	cs.sendTerminalBytes([]byte(cmd + "\r"))
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) setTerminalDraft(val string) {
	ts := cs.ensureTerminalState()
	if ts == nil {
		return
	}
	ts.mu.Lock()
	ts.draft = val
	ts.mu.Unlock()
}

func (cs *controllerSession) clearTerminalScreen() {
	ts := cs.ensureTerminalState()
	if ts == nil {
		return
	}
	ts.screen.Clear()
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) pasteToTerminal() {
	kind, data, err := clipboard.New().Read()
	if err != nil || kind != clipboard.KindText || len(data) == 0 {
		return
	}
	cs.sendTerminalBytes(data)
}

func (cs *controllerSession) terminalSnapshot() uibridge.TerminalSessionState {
	if cs == nil || cs.term == nil || !cs.term.headless.Load() {
		return uibridge.TerminalSessionState{}
	}
	ts := cs.term
	lines, _, _, _, _, title := ts.screen.Snapshot()
	if len(lines) > 400 {
		lines = lines[len(lines)-400:]
	}
	ts.mu.Lock()
	st := uibridge.TerminalSessionState{
		Active:    true,
		Ready:     ts.ready.Load(),
		Shell:     ts.shell,
		Title:     title,
		Lines:     lines,
		Draft:     ts.draft,
		Exited:    ts.exited,
		ExitCode:  ts.exitCode,
		ErrorText: ts.errText,
	}
	ts.mu.Unlock()
	return st
}

func (cs *controllerSession) renderLegacyTerminalStage(c *ui.Context, p palette) {
	st := cs.terminalSnapshot()
	ui.Column(c).Fill().Padding(12).Gap(8).Background(p.StageBG).Children(func() {
		ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			badge := tr("CLI Terminal")
			if st.Shell != "" {
				badge += " · " + filepath.Base(st.Shell)
			}
			pillBadge(c, p, badge, badgeSuccess)
			if st.Title != "" {
				ui.Text(c, st.Title).FontSize(11).TextColor(p.TextMuted).SingleLine().Grow(1)
			} else {
				ui.Box(c).Grow(1)
			}
			for _, item := range []struct{ label, key string }{
				{"Esc", "esc"}, {"Tab", "tab"}, {"Ctrl+C", "ctrl+c"}, {"Ctrl+D", "ctrl+d"},
				{"↑", "up"}, {"↓", "down"}, {"←", "left"}, {"→", "right"},
			} {
				k := item.key
				sessionToolButton(c, p, item.label, false, false, false, func() { cs.sendTerminalSpecialKey(k) }).Height(24)
			}
			sessionToolButton(c, p, tr("Paste"), false, false, false, cs.pasteToTerminal).Height(24)
			sessionToolButton(c, p, tr("Clear"), false, false, false, cs.clearTerminalScreen).Height(24)
			if st.Exited {
				sessionToolButton(c, p, tr("Restart shell"), true, false, false, cs.restartRemoteTerminal).Height(24)
			}
		})

		if st.ErrorText != "" {
			ui.Text(c, st.ErrorText).FontSize(11.5).TextColor(p.Danger)
		}

		ui.Scroll(c).WidthPercent(100).Grow(1).MinHeight(0).Padding(10).Radius(8).
			Background(p.CardBG).Border(1, p.Border).Children(func() {
			output := strings.Join(st.Lines, "\n")
			if output == "" {
				output = tr("Waiting for remote shell…")
			}
			ui.Text(c, output).Font("monospace").FontSize(12.5).LineHeight(1.4).TextColor(p.Text).Selectable()
		})

		draft := st.Draft
		ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Row(c).Grow(1).Height(34).Padding(0, 10).Radius(6).Background(p.CardBG).Border(1, p.Border).AlignItems(ui.Center).Children(func() {
				inp := ui.TextInputBase(c, &draft).
					Placeholder(tr("Type command and press Enter…")).
					Grow(1).HeightPercent(100).FocusRing(false).FontSize(12.5).
					TextColor(p.Text).PlaceholderColor(p.TextMuted).AutoFocus()
				if inp.Changed() {
					cs.setTerminalDraft(draft)
				}
				if inp.Submitted() {
					cs.submitTerminalDraft()
				}
			})
			primaryButton(c, p, "Send", nil, false, cs.submitTerminalDraft).Height(34)
		})
	})
}
