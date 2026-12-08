package agentcli

import (
	"strings"

	"syngnat.top/deskpeer/internal/protocol"
)

func (p *StreamParser) parseClaude(obj map[string]any) []protocol.AgentStreamEvent {
	evType := strings.ToLower(getString(obj, "type"))
	sessionID := getString(obj, "session_id", "conversation_id")
	var discoveredNewID bool
	if sessionID != "" {
		_, discoveredNewID = p.captureConversationID(sessionID)
	}

	switch evType {
	case "system":
		subtype := strings.ToLower(getString(obj, "subtype"))
		model := getString(obj, "model")
		// Emit session_init only on explicit subtype=="init" or the very first
		// time a session_id is discovered, avoiding spurious session_init events
		// with empty model on hook_response / compact_boundary system frames.
		if subtype == "init" || (subtype == "" && discoveredNewID) {
			return []protocol.AgentStreamEvent{{
				Kind:           protocol.AgentEventSessionInit,
				ConversationID: p.conversationID,
				Model:          model,
			}}
		}
		return nil

	case "stream_event":
		inner := getMap(obj, "event")
		if inner == nil {
			return nil
		}
		return p.parseClaudeStreamEvent(inner)

	case "assistant":
		msg := getMap(obj, "message")
		if msg == nil {
			return nil
		}
		var out []protocol.AgentStreamEvent
		var sawText, sawThinking bool
		for _, rawBlock := range getSlice(msg, "content") {
			block, ok := rawBlock.(map[string]any)
			if !ok {
				continue
			}
			bType := strings.ToLower(getString(block, "type"))
			switch bType {
			case "text":
				sawText = true
				if text := getString(block, "text"); text != "" && !p.claudeStreamedText {
					out = append(out, protocol.AgentStreamEvent{
						Kind: protocol.AgentEventTextDelta,
						Text: text,
					})
				}
			case "thinking":
				sawThinking = true
				if thinking := getString(block, "thinking", "text"); thinking != "" && !p.claudeStreamedThinking {
					out = append(out, protocol.AgentStreamEvent{
						Kind: protocol.AgentEventThinkingDelta,
						Text: thinking,
					})
				}
			case "tool_use":
				id := getString(block, "id")
				name := getString(block, "name")
				summary := summarizeAny(block["input"])
				if id != "" && p.seenToolStart[id] {
					if summary != "" {
						out = append(out, protocol.AgentStreamEvent{
							Kind:        protocol.AgentEventToolUpdate,
							ToolID:      id,
							ToolName:    name,
							ToolSummary: summary,
						})
					}
				} else {
					if id != "" {
						p.seenToolStart[id] = true
					}
					out = append(out, protocol.AgentStreamEvent{
						Kind:        protocol.AgentEventToolStart,
						ToolID:      id,
						ToolName:    name,
						ToolSummary: summary,
					})
				}
			}
		}
		if sawText {
			p.claudeStreamedText = false
		}
		if sawThinking {
			p.claudeStreamedThinking = false
		}
		return out

	case "user":
		msg := getMap(obj, "message")
		if msg == nil {
			return nil
		}
		var out []protocol.AgentStreamEvent
		for _, rawBlock := range getSlice(msg, "content") {
			block, ok := rawBlock.(map[string]any)
			if !ok {
				continue
			}
			if strings.ToLower(getString(block, "type")) != "tool_result" {
				continue
			}
			toolID := getString(block, "tool_use_id", "id")
			success := !getBool(block, "is_error")
			out = append(out, protocol.AgentStreamEvent{
				Kind:        protocol.AgentEventToolEnd,
				ToolID:      toolID,
				ToolOutput:  extractContentText(block["content"]),
				ToolSuccess: boolPtr(success),
			})
		}
		return out

	case "result":
		p.sawTurnDone = true
		usage := getMap(obj, "usage")
		ev := protocol.AgentStreamEvent{
			Kind:           protocol.AgentEventTurnDone,
			ConversationID: p.conversationID,
			DurationMs:     getInt64(obj, "duration_ms"),
			InputTokens:    getInt(usage, "input_tokens"),
			OutputTokens:   getInt(usage, "output_tokens"),
		}
		isErr := getBool(obj, "is_error") || strings.EqualFold(getString(obj, "subtype"), "error")
		if isErr {
			errText := getString(obj, "error", "result", "message")
			if errText == "" {
				if errs := getSlice(obj, "errors"); len(errs) > 0 {
					errText = strings.TrimSpace(extractContentText(errs))
				}
			}
			if errText == "" {
				errText = "agent turn failed"
			}
			ev.Error = errText
			return []protocol.AgentStreamEvent{
				{Kind: protocol.AgentEventError, Error: errText},
				ev,
			}
		}
		var out []protocol.AgentStreamEvent
		if !p.emittedText {
			if finalText := getString(obj, "result"); finalText != "" {
				out = append(out, protocol.AgentStreamEvent{
					Kind: protocol.AgentEventTextDelta,
					Text: finalText,
				})
			}
		}
		out = append(out, ev)
		return out

	case "error":
		return []protocol.AgentStreamEvent{{
			Kind:  protocol.AgentEventError,
			Error: extractErrorMessage(obj),
		}}
	}
	return nil
}

func (p *StreamParser) parseClaudeStreamEvent(ev map[string]any) []protocol.AgentStreamEvent {
	innerType := strings.ToLower(getString(ev, "type"))
	index := getInt(ev, "index")
	switch innerType {
	case "content_block_start":
		cb := getMap(ev, "content_block")
		if cb == nil {
			return nil
		}
		if strings.ToLower(getString(cb, "type")) == "tool_use" {
			id := getString(cb, "id")
			name := getString(cb, "name")
			if id != "" {
				p.claudeToolByIndex[index] = id
				p.seenToolStart[id] = true
			}
			return []protocol.AgentStreamEvent{{
				Kind:        protocol.AgentEventToolStart,
				ToolID:      id,
				ToolName:    name,
				ToolSummary: summarizeAny(cb["input"]),
			}}
		}
	case "content_block_delta":
		delta := getMap(ev, "delta")
		if delta == nil {
			return nil
		}
		switch strings.ToLower(getString(delta, "type")) {
		case "text_delta":
			if text := getString(delta, "text"); text != "" {
				p.claudeStreamedText = true
				return []protocol.AgentStreamEvent{{
					Kind: protocol.AgentEventTextDelta,
					Text: text,
				}}
			}
		case "thinking_delta":
			if thinking := getString(delta, "thinking", "text"); thinking != "" {
				p.claudeStreamedThinking = true
				return []protocol.AgentStreamEvent{{
					Kind: protocol.AgentEventThinkingDelta,
					Text: thinking,
				}}
			}
		case "input_json_delta":
			// Intentionally do not write raw streaming JSON argument fragments
			// into ToolOutput; the full parsed ToolSummary arrives on the
			// subsequent assistant tool_use block.
			return nil
		}
	}
	return nil
}
