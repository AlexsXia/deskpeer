package main

import (
	"fmt"
	"io"
	"strings"
	"sync"

	"syngnat.top/deskpeer/internal/agentcli"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/terminal"
)

const agentMaxPtyOpQueue = 64

type agentPtyOpKind int

const (
	agentPtyOpOpen agentPtyOpKind = iota + 1
	agentPtyOpResize
	agentPtyOpClose
)

type agentPtyOp struct {
	kind  agentPtyOpKind
	epoch uint64
	msg   protocol.AgentMessage
}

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

// enqueueAgentPtyOp assigns a monotonic epoch synchronously in wire arrival
// order and feeds a single per-session worker so pty_open, pty_resize, and
// pty_close never reorder or kill a newer PTY.
func (s *liveSession) enqueueAgentPtyOp(kind agentPtyOpKind, msg protocol.AgentMessage) bool {
	s.agentMu.Lock()
	defer s.agentMu.Unlock()
	if s.agentClosed {
		return true
	}
	s.agentPtySeq++
	epoch := s.agentPtySeq
	if kind == agentPtyOpOpen || kind == agentPtyOpClose {
		s.agentPtyCutoffEpoch = epoch
	}
	op := agentPtyOp{kind: kind, epoch: epoch, msg: msg}
	if kind == agentPtyOpResize && len(s.agentPtyOps) > 0 && s.agentPtyOps[len(s.agentPtyOps)-1].kind == agentPtyOpResize {
		s.agentPtyOps[len(s.agentPtyOps)-1] = op
	} else {
		if len(s.agentPtyOps) >= agentMaxPtyOpQueue {
			return false
		}
		s.agentPtyOps = append(s.agentPtyOps, op)
	}
	if !s.agentPtyRunning {
		s.agentPtyRunning = true
		go s.runAgentPtyWorker()
	}
	return true
}

func (s *liveSession) runAgentPtyWorker() {
	for {
		s.agentMu.Lock()
		if s.agentClosed || len(s.agentPtyOps) == 0 {
			if s.agentClosed {
				s.agentPtyOps = nil
			}
			s.agentPtyRunning = false
			s.agentMu.Unlock()
			return
		}
		op := s.agentPtyOps[0]
		s.agentPtyOps = s.agentPtyOps[1:]
		s.agentMu.Unlock()

		switch op.kind {
		case agentPtyOpOpen:
			s.execAgentPtyOpen(op)
		case agentPtyOpResize:
			s.execAgentPtyResize(op)
		case agentPtyOpClose:
			s.execAgentPtyClose(op)
		}
	}
}

func (s *liveSession) isPtyOpSuperseded(epoch uint64) bool {
	s.agentMu.Lock()
	defer s.agentMu.Unlock()
	return s.agentClosed || epoch < s.agentPtyCutoffEpoch
}

func (s *liveSession) execAgentPtyOpen(op agentPtyOp) {
	msg := op.msg
	if s.isPtyOpSuperseded(op.epoch) {
		return
	}
	if err := s.validateGuestConversationResume(msg.ConversationID); err != nil {
		s.sendAgentError(msg.RequestID, "", msg.AgentID, "conversation_not_allowed", err.Error())
		return
	}
	policy, resolvedAgent, realCwd, err := s.resolveAgentAndCwd(msg.AgentID, msg.Cwd)
	if err != nil {
		s.sendAgentError(msg.RequestID, "", msg.AgentID, agentCLIErrorCode(err), err.Error())
		return
	}
	if s.isPtyOpSuperseded(op.epoch) {
		return
	}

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
		Mode:           msg.Mode,
		Model:          msg.Model,
		Cols:           cols,
		Rows:           rows,
	})
	if err != nil {
		s.sendAgentError(msg.RequestID, "", resolvedAgent.ID, agentCLIErrorCode(err), err.Error())
		return
	}
	if s.isPtyOpSuperseded(op.epoch) || !runner.IsActivePTY(ptySess) {
		runner.ClearPTYIf(ptySess)
		_ = ptySess.Close()
		return
	}

	writer := newAgentPtyWriter(ptySess)
	s.agentMu.Lock()
	if s.agentClosed || op.epoch < s.agentPtyCutoffEpoch {
		s.agentMu.Unlock()
		writer.close()
		runner.ClearPTYIf(ptySess)
		_ = ptySess.Close()
		return
	}
	oldWriter := s.agentPtyWriter
	s.agentPtyWriter = writer
	s.agentPtyActiveEpoch = op.epoch
	s.agentPtyReqID = msg.RequestID
	s.agentPtyAgentID = resolvedAgent.ID
	s.agentPtyCwd = realCwd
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
	go s.streamAgentPTYOutput(runner, ptySess, writer, resolvedAgent.ID, realCwd, msg.RequestID, op.epoch)
}

func (s *liveSession) execAgentPtyResize(op agentPtyOp) {
	msg := op.msg
	s.agentMu.Lock()
	if s.agentClosed || op.epoch < s.agentPtyCutoffEpoch {
		s.agentMu.Unlock()
		return
	}
	activeAgentID := s.agentPtyAgentID
	activeCwd := s.agentPtyCwd
	s.agentMu.Unlock()

	if strings.TrimSpace(activeAgentID) == "" {
		activeAgentID = msg.AgentID
	}
	if !s.checkAgentPolicyStillAllowedThrottled(msg.RequestID, activeAgentID, activeCwd) {
		return
	}
	if runner := s.ensureAgentRunner(); runner != nil {
		if err := runner.ResizePTY(msg.Cols, msg.Rows); err != nil {
			s.sendAgentError(msg.RequestID, "", activeAgentID, "pty_resize_failed", err.Error())
		}
	}
}

func (s *liveSession) execAgentPtyClose(op agentPtyOp) {
	s.agentMu.Lock()
	// Never close a PTY opened at a strictly newer epoch than this close op.
	if s.agentPtyActiveEpoch == 0 || s.agentPtyActiveEpoch > op.epoch {
		s.agentMu.Unlock()
		return
	}
	runner := s.agentRunner
	writer := s.agentPtyWriter
	s.agentPtyWriter = nil
	s.agentPtyActiveEpoch = 0
	s.agentPtyReqID = ""
	s.agentPtyAgentID = ""
	s.agentPtyCwd = ""
	s.agentMu.Unlock()
	if writer != nil {
		writer.close()
	}
	if runner != nil {
		_ = runner.ClosePTY()
	}
}

func (s *liveSession) streamAgentPTYOutput(runner *agentcli.Runner, sess *terminal.Session, writer *agentPtyWriter, agentID, cwd, requestID string, epoch uint64) {
	buf := make([]byte, agentPTYReadChunk)
	for {
		n, err := sess.Read(buf)
		if n > 0 && runner.IsActivePTY(sess) {
			if !s.checkAgentPolicyStillAllowedThrottled(requestID, agentID, cwd) {
				break
			}
			s.sendAgentMsg(protocol.AgentMessage{
				Type:      protocol.AgentMsgPtyOutput,
				RequestID: requestID,
				AgentID:   agentID,
				Data:      protocol.EncodeAgentPtyData(buf[:n]),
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
	}
	s.agentMu.Lock()
	if s.agentPtyWriter == writer {
		s.agentPtyWriter = nil
	}
	if s.agentPtyActiveEpoch == epoch {
		s.agentPtyActiveEpoch = 0
		s.agentPtyReqID = ""
		s.agentPtyAgentID = ""
		s.agentPtyCwd = ""
	}
	s.agentMu.Unlock()
	_ = sess.Close()
	if wasActive {
		s.sendAgentMsg(protocol.AgentMessage{
			Type:      protocol.AgentMsgPtyExit,
			RequestID: requestID,
			AgentID:   agentID,
			ExitCode:  code,
		})
	}
}

func (s *liveSession) handleAgentPtyInput(msg protocol.AgentMessage) {
	s.agentMu.Lock()
	writer := s.agentPtyWriter
	activeAgentID := s.agentPtyAgentID
	activeCwd := s.agentPtyCwd
	s.agentMu.Unlock()
	if strings.TrimSpace(activeAgentID) == "" {
		activeAgentID = msg.AgentID
	}
	if !s.checkAgentPolicyStillAllowedThrottled(msg.RequestID, activeAgentID, activeCwd) {
		return
	}
	raw, err := protocol.DecodeAgentPtyData(msg.Data)
	if err != nil {
		s.sendAgentError(msg.RequestID, "", activeAgentID, "invalid_pty_input", err.Error())
		return
	}
	if len(raw) == 0 {
		return
	}
	if writer == nil {
		s.sendAgentError(msg.RequestID, "", activeAgentID, "pty_not_active", agentcli.ErrPTYNotActive.Error())
		return
	}
	if err := writer.enqueue(raw); err != nil {
		s.sendAgentError(msg.RequestID, "", activeAgentID, agentCLIErrorCode(err), err.Error())
	}
}
