package main

import (
	"fmt"
	"io"
	"sync"

	"syngnat.top/deskpeer/internal/agentcli"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/terminal"
)

type agentPtyWriter struct {
	sess      *terminal.Session
	ch        chan []byte
	closeOnce sync.Once
	mu        sync.Mutex
	closed    bool
}

func newAgentPtyWriter(sess *terminal.Session) *agentPtyWriter {
	w := &agentPtyWriter{
		sess: sess,
		ch:   make(chan []byte, agentPtyInputQueueCap),
	}
	go func() {
		for chunk := range w.ch {
			if _, err := w.sess.Write(chunk); err != nil {
				w.close()
				return
			}
		}
	}()
	return w
}

func (w *agentPtyWriter) enqueue(data []byte) error {
	if w == nil || len(data) == 0 {
		return agentcli.ErrPTYNotActive
	}
	copied := append([]byte(nil), data...)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return agentcli.ErrPTYNotActive
	}
	select {
	case w.ch <- copied:
		return nil
	default:
		return errAgentPTYBackpressure
	}
}

func (w *agentPtyWriter) close() {
	if w == nil {
		return
	}
	w.mu.Lock()
	w.closed = true
	w.closeOnce.Do(func() { close(w.ch) })
	w.mu.Unlock()
}

func (s *liveSession) handleAgentPtyOpen(msg protocol.AgentMessage) {
	if err := s.validateGuestConversationResume(msg.ConversationID); err != nil {
		s.sendAgentError(msg.RequestID, "", msg.AgentID, "conversation_not_allowed", err.Error())
		return
	}
	policy, resolvedAgent, realCwd, err := s.resolveAgentAndCwd(msg.AgentID, msg.Cwd)
	if err != nil {
		s.sendAgentError(msg.RequestID, "", msg.AgentID, agentCLIErrorCode(err), err.Error())
		return
	}

	// Serialize PTY open/close transitions so concurrent pty_open / pty_close
	// requests can never emit stale or out-of-order pty_ready frames.
	s.agentPtyOpMu.Lock()
	defer s.agentPtyOpMu.Unlock()

	runner := s.ensureAgentRunner()
	if runner == nil || s.isAgentClosed() {
		return
	}
	cols, rows := protocol.ClampTerminalSize(msg.Cols, msg.Rows)
	ptySess, err := runner.OpenPTY(agentcli.PTYOpenRequest{
		Agent:          resolvedAgent,
		Cwd:            realCwd,
		AllowedRoots:   policy.AllowedRoots,
		ConversationID: msg.ConversationID,
		Cols:           cols,
		Rows:           rows,
	})
	if err != nil {
		s.sendAgentError(msg.RequestID, "", resolvedAgent.ID, agentCLIErrorCode(err), err.Error())
		return
	}
	if s.isAgentClosed() || !runner.IsActivePTY(ptySess) {
		_ = ptySess.Close()
		return
	}

	writer := newAgentPtyWriter(ptySess)
	s.agentMu.Lock()
	if s.agentClosed {
		s.agentMu.Unlock()
		writer.close()
		_ = ptySess.Close()
		return
	}
	oldWriter := s.agentPtyWriter
	s.agentPtyWriter = writer
	s.agentMu.Unlock()
	if oldWriter != nil {
		oldWriter.close()
	}

	s.addHostAudit("agent", fmt.Sprintf("正在远程使用 Agent CLI 终端（%s）", resolvedAgent.ID))
	s.publishHostPresence()

	s.sendAgentMsg(protocol.AgentMessage{
		Type:           protocol.AgentMsgPtyReady,
		RequestID:      msg.RequestID,
		AgentID:        resolvedAgent.ID,
		Cwd:            realCwd,
		ConversationID: msg.ConversationID,
		Cols:           cols,
		Rows:           rows,
	})
	go s.streamAgentPTYOutput(runner, ptySess, writer, resolvedAgent.ID)
}

func (s *liveSession) closeAgentPTYAsync() {
	s.agentPtyOpMu.Lock()
	defer s.agentPtyOpMu.Unlock()
	s.agentMu.Lock()
	runner := s.agentRunner
	writer := s.agentPtyWriter
	s.agentPtyWriter = nil
	s.agentMu.Unlock()
	if writer != nil {
		writer.close()
	}
	if runner != nil {
		_ = runner.ClosePTY()
	}
}

func (s *liveSession) streamAgentPTYOutput(runner *agentcli.Runner, sess *terminal.Session, writer *agentPtyWriter, agentID string) {
	buf := make([]byte, agentPTYReadChunk)
	for {
		n, err := sess.Read(buf)
		if n > 0 && runner.IsActivePTY(sess) {
			s.sendAgentMsg(protocol.AgentMessage{
				Type:    protocol.AgentMsgPtyOutput,
				AgentID: agentID,
				Data:    protocol.EncodeAgentPtyData(buf[:n]),
			})
		}
		if err != nil {
			if err != io.EOF && s.agent != nil && s.agent.log != nil {
				s.agent.log.Debug("agent PTY read stopped", "agent_id", agentID, "err", err)
			}
			break
		}
	}
	code, _ := sess.Wait()
	wasActive := runner.ClearPTYIf(sess)
	if writer != nil {
		writer.close()
		s.agentMu.Lock()
		if s.agentPtyWriter == writer {
			s.agentPtyWriter = nil
		}
		s.agentMu.Unlock()
	}
	_ = sess.Close()
	if wasActive {
		s.sendAgentMsg(protocol.AgentMessage{
			Type:     protocol.AgentMsgPtyExit,
			AgentID:  agentID,
			ExitCode: code,
		})
	}
}

func (s *liveSession) handleAgentPtyInput(msg protocol.AgentMessage) {
	if !s.checkAgentPolicyStillEnabledThrottled(msg.RequestID, msg.AgentID) {
		return
	}
	raw, err := protocol.DecodeAgentPtyData(msg.Data)
	if err != nil {
		s.sendAgentError(msg.RequestID, "", msg.AgentID, "invalid_pty_input", err.Error())
		return
	}
	if len(raw) == 0 {
		return
	}
	s.agentMu.Lock()
	writer := s.agentPtyWriter
	s.agentMu.Unlock()
	if writer == nil {
		s.sendAgentError(msg.RequestID, "", msg.AgentID, "pty_not_active", agentcli.ErrPTYNotActive.Error())
		return
	}
	if err := writer.enqueue(raw); err != nil {
		s.sendAgentError(msg.RequestID, "", msg.AgentID, agentCLIErrorCode(err), err.Error())
	}
}
