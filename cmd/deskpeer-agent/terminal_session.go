package main

import (
	"encoding/json"
	"io"
	"strings"

	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
	"syngnat.top/deskpeer/internal/terminal"
)

func (s *liveSession) terminalAllowed() bool {
	if s == nil || envFlag("DESKPEER_DISABLE_TERMINAL") {
		return false
	}
	if !s.currentPermissions().Terminal {
		return false
	}
	return s.headless || envFlag("DESKPEER_ALLOW_TERMINAL")
}

func (s *liveSession) sendTerminalMode() {
	control := s.controlChannel()
	if control == nil {
		return
	}
	enabled := true
	_ = session.SendControl(control, protocol.ControlMessage{
		Type:    protocol.ControlTerminalMode,
		Enabled: &enabled,
		Message: terminal.ResolveShell(""),
	})
}

func (s *liveSession) terminalChannel() *webrtc.DataChannel {
	s.channelsMu.RLock()
	defer s.channelsMu.RUnlock()
	return s.channels.Terminal
}

func (s *liveSession) sendTerminalMsg(msg protocol.TerminalMessage) {
	dc := s.terminalChannel()
	if dc == nil || dc.ReadyState() != webrtc.DataChannelStateOpen {
		return
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		return
	}
	_ = dc.SendText(string(raw))
}

func (s *liveSession) attachTerminalChannel(dc *webrtc.DataChannel) {
	s.channelsMu.Lock()
	s.channels.Terminal = dc
	s.channelsMu.Unlock()

	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		s.handleTerminalMessage(msg.Data)
	})
	dc.OnClose(func() {
		s.stopTerminal()
	})
}

func (s *liveSession) ensureTerminalStarted(cols, rows int) (*terminal.Session, bool, error) {
	if s == nil || (s.ctx != nil && s.ctx.Err() != nil) {
		return nil, false, io.ErrClosedPipe
	}
	cols, rows = protocol.ClampTerminalSize(cols, rows)
	s.terminalMu.Lock()
	if s.termSess != nil {
		sess := s.termSess
		s.terminalMu.Unlock()
		return sess, false, nil
	}
	if s.ctx != nil && s.ctx.Err() != nil {
		s.terminalMu.Unlock()
		return nil, false, io.ErrClosedPipe
	}
	sess, err := terminal.Start(terminal.Options{
		Cols: cols,
		Rows: rows,
	})
	if err != nil {
		s.terminalMu.Unlock()
		return nil, false, err
	}
	s.termSess = sess
	s.terminalMu.Unlock()

	s.sendTerminalMsg(protocol.TerminalMessage{
		Type:  protocol.TerminalMsgReady,
		Shell: sess.Shell(),
		Cols:  cols,
		Rows:  rows,
	})
	go s.streamTerminalOutput(sess)
	return sess, true, nil
}

func (s *liveSession) streamTerminalOutput(sess *terminal.Session) {
	buf := make([]byte, 4096)
	for {
		n, err := sess.Read(buf)
		if n > 0 {
			s.sendTerminalMsg(protocol.TerminalMessage{
				Type: protocol.TerminalMsgOutput,
				Data: protocol.EncodeTerminalData(buf[:n]),
			})
		}
		if err != nil {
			if err != io.EOF && s.agent != nil && s.agent.log != nil {
				s.agent.log.Debug("terminal read stopped", "err", err)
			}
			break
		}
	}
	code, _ := sess.Wait()
	s.terminalMu.Lock()
	if s.termSess == sess {
		s.termSess = nil
	}
	s.terminalMu.Unlock()
	_ = sess.Close()
	s.sendTerminalMsg(protocol.TerminalMessage{
		Type: protocol.TerminalMsgExit,
		Code: code,
	})
}

func (s *liveSession) handleTerminalMessage(raw []byte) {
	if !s.terminalAllowed() {
		s.sendTerminalMsg(protocol.TerminalMessage{
			Type:  protocol.TerminalMsgError,
			Error: "remote terminal is not enabled on this host",
		})
		return
	}
	var msg protocol.TerminalMessage
	if err := json.Unmarshal(raw, &msg); err != nil {
		return
	}
	switch strings.ToLower(strings.TrimSpace(msg.Type)) {
	case protocol.TerminalMsgOpen:
		cols, rows := protocol.ClampTerminalSize(msg.Cols, msg.Rows)
		sess, started, err := s.ensureTerminalStarted(cols, rows)
		if err != nil {
			s.sendTerminalMsg(protocol.TerminalMessage{
				Type:  protocol.TerminalMsgError,
				Error: err.Error(),
			})
			return
		}
		_ = sess.Resize(cols, rows)
		if !started {
			s.sendTerminalMsg(protocol.TerminalMessage{
				Type:  protocol.TerminalMsgReady,
				Shell: sess.Shell(),
				Cols:  cols,
				Rows:  rows,
			})
		}
	case protocol.TerminalMsgInput:
		data, err := protocol.DecodeTerminalData(msg.Data)
		if err != nil || len(data) == 0 {
			return
		}
		sess, _, err := s.ensureTerminalStarted(msg.Cols, msg.Rows)
		if err != nil {
			s.sendTerminalMsg(protocol.TerminalMessage{
				Type:  protocol.TerminalMsgError,
				Error: err.Error(),
			})
			return
		}
		_, _ = sess.Write(data)
	case protocol.TerminalMsgResize:
		cols, rows := protocol.ClampTerminalSize(msg.Cols, msg.Rows)
		s.terminalMu.Lock()
		sess := s.termSess
		s.terminalMu.Unlock()
		if sess != nil {
			_ = sess.Resize(cols, rows)
		}
	case protocol.TerminalMsgClose:
		s.stopTerminal()
	}
}

func (s *liveSession) stopTerminal() {
	if s == nil {
		return
	}
	s.terminalMu.Lock()
	sess := s.termSess
	s.termSess = nil
	s.terminalMu.Unlock()
	if sess != nil {
		_ = sess.Close()
	}
}
