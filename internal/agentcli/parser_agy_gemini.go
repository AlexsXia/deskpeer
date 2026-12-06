package agentcli

import (
	"strings"

	"syngnat.top/deskpeer/internal/protocol"
)

func (p *StreamParser) parseGemini(obj map[string]any) []protocol.AgentStreamEvent {
	evType := strings.ToLower(getString(obj, "type"))
	if cid := getString(obj, "session_id", "conversation_id"); cid != "" {
		p.captureConversationID(cid)
	}
	switch evType {
	case "init", "session_init":
		return []protocol.AgentStreamEvent{{
			Kind:           protocol.AgentEventSessionInit,
			ConversationID: p.conversationID,
			Model:          getString(obj, "model"),
		}}

	case "message":
		if strings.EqualFold(getString(obj, "role"), "user") {
			return nil
		}
		text := getString(obj, "content", "text", "delta")
		if text == "" {
			return nil
		}
		return []protocol.AgentStreamEvent{{
			Kind: protocol.AgentEventTextDelta,
			Text: text,
		}}

	case "thought", "thinking", "thinking_delta":
		text := getString(obj, "content", "text", "delta", "thinking")
		if text == "" {
			return nil
		}
		return []protocol.AgentStreamEvent{{
			Kind: protocol.AgentEventThinkingDelta,
			Text: text,
		}}

	case "tool_use", "tool_call", "tool_start":
		id := getString(obj, "tool_id", "id")
		name := getString(obj, "tool_name", "name")
		summary := getString(obj, "tool_summary", "summary")
		if summary == "" {
			summary = summarizeAny(firstNonNil(obj["parameters"], obj["input"], obj["args"]))
		}
		return []protocol.AgentStreamEvent{{
			Kind:        protocol.AgentEventToolStart,
			ToolID:      id,
			ToolName:    name,
			ToolSummary: summary,
		}}

	case "tool_update":
		return []protocol.AgentStreamEvent{{
			Kind:        protocol.AgentEventToolUpdate,
			ToolID:      getString(obj, "tool_id", "id"),
			ToolName:    getString(obj, "tool_name", "name"),
			ToolSummary: getString(obj, "tool_summary", "summary"),
			ToolOutput:  getString(obj, "tool_output", "output", "delta"),
		}}

	case "tool_result", "tool_end":
		status := strings.ToLower(getString(obj, "status"))
		success := status != "error" && status != "failed" && !getBool(obj, "is_error")
		if s, ok := getOptionalBool(obj, "tool_success", "success"); ok {
			success = s
		}
		return []protocol.AgentStreamEvent{{
			Kind:        protocol.AgentEventToolEnd,
			ToolID:      getString(obj, "tool_id", "id"),
			ToolName:    getString(obj, "tool_name", "name"),
			ToolOutput:  extractContentText(firstNonNil(obj["output"], obj["tool_output"], obj["content"])),
			ToolSuccess: boolPtr(success),
		}}

	case "result", "turn_done", "done":
		p.sawTurnDone = true
		stats := firstNonNilMap(getMap(obj, "stats"), getMap(obj, "usage"))
		dur := getInt64(obj, "duration_ms")
		if dur == 0 {
			dur = getInt64(stats, "duration_ms")
		}
		ev := protocol.AgentStreamEvent{
			Kind:           protocol.AgentEventTurnDone,
			ConversationID: p.conversationID,
			DurationMs:     dur,
			InputTokens:    firstNonZero(getInt(obj, "input_tokens"), getInt(stats, "input_tokens")),
			OutputTokens:   firstNonZero(getInt(obj, "output_tokens"), getInt(stats, "output_tokens")),
		}
		if getBool(obj, "is_error") || strings.EqualFold(getString(obj, "status"), "error") || hasErrorField(obj) {
			errMsg := extractErrorMessage(obj)
			ev.Error = errMsg
			return []protocol.AgentStreamEvent{
				{Kind: protocol.AgentEventError, Error: errMsg},
				ev,
			}
		}
		return []protocol.AgentStreamEvent{ev}

	case "error":
		return []protocol.AgentStreamEvent{{
			Kind:  protocol.AgentEventError,
			Error: extractErrorMessage(obj),
		}}
	}
	return nil
}

func (p *StreamParser) parseAgy(obj map[string]any) []protocol.AgentStreamEvent {
	evType := strings.ToLower(getString(obj, "type"))
	cid := getString(obj, "conversation_id", "session_id", "thread_id")
	var out []protocol.AgentStreamEvent
	if cid != "" {
		_, changed := p.captureConversationID(cid)
		if changed && evType != "init" && evType != "session_init" && evType != "system" && evType != "result" && evType != "turn_done" && evType != "done" {
			out = append(out, protocol.AgentStreamEvent{
				Kind:           protocol.AgentEventSessionInit,
				ConversationID: cid,
				Model:          getString(obj, "model"),
			})
		}
	}

	switch evType {
	case "init", "session_init", "system":
		return []protocol.AgentStreamEvent{{
			Kind:           protocol.AgentEventSessionInit,
			ConversationID: p.conversationID,
			Model:          getString(obj, "model"),
		}}

	case "step_update":
		if thinking := getString(obj, "thinking_delta", "thinking", "thought"); thinking != "" {
			out = append(out, protocol.AgentStreamEvent{
				Kind: protocol.AgentEventThinkingDelta,
				Text: thinking,
			})
		}
		if text := getString(obj, "text_delta", "text", "delta"); text != "" {
			out = append(out, protocol.AgentStreamEvent{
				Kind: protocol.AgentEventTextDelta,
				Text: text,
			})
		}
		if toolInfo := getMap(obj, "tool_info"); toolInfo != nil {
			out = append(out, p.parseAgyToolInfo(toolInfo)...)
		}
		if len(out) == 0 {
			if status := getString(obj, "status", "message"); status != "" {
				out = append(out, protocol.AgentStreamEvent{
					Kind:   protocol.AgentEventStatus,
					Status: status,
				})
			}
		}
		return out

	case "thinking_delta", "thinking", "thought":
		if text := getString(obj, "text", "delta", "thinking", "content"); text != "" {
			out = append(out, protocol.AgentStreamEvent{
				Kind: protocol.AgentEventThinkingDelta,
				Text: text,
			})
		}
		return out

	case "text_delta", "text", "assistant", "message":
		if evType == "message" && strings.EqualFold(getString(obj, "role"), "user") {
			return out
		}
		if text := getString(obj, "text", "delta", "content"); text != "" {
			out = append(out, protocol.AgentStreamEvent{
				Kind: protocol.AgentEventTextDelta,
				Text: text,
			})
		}
		return out

	case "tool_start", "tool_use", "tool_call":
		summary := getString(obj, "tool_summary", "summary")
		if summary == "" {
			summary = summarizeAny(firstNonNil(obj["input"], obj["parameters"], obj["args"]))
		}
		out = append(out, protocol.AgentStreamEvent{
			Kind:        protocol.AgentEventToolStart,
			ToolID:      getString(obj, "tool_id", "id"),
			ToolName:    getString(obj, "tool_name", "name"),
			ToolSummary: summary,
		})
		return out

	case "tool_update", "tool_progress":
		out = append(out, protocol.AgentStreamEvent{
			Kind:        protocol.AgentEventToolUpdate,
			ToolID:      getString(obj, "tool_id", "id"),
			ToolName:    getString(obj, "tool_name", "name"),
			ToolSummary: getString(obj, "tool_summary", "summary"),
			ToolOutput:  getString(obj, "tool_output", "output", "delta"),
		})
		return out

	case "tool_end", "tool_result":
		status := strings.ToLower(getString(obj, "status"))
		success := status != "error" && status != "failed" && !getBool(obj, "is_error")
		if s, ok := getOptionalBool(obj, "tool_success", "success"); ok {
			success = s
		}
		out = append(out, protocol.AgentStreamEvent{
			Kind:        protocol.AgentEventToolEnd,
			ToolID:      getString(obj, "tool_id", "id"),
			ToolName:    getString(obj, "tool_name", "name"),
			ToolOutput:  extractContentText(firstNonNil(obj["tool_output"], obj["output"], obj["content"])),
			ToolSuccess: boolPtr(success),
		})
		return out

	case "status":
		out = append(out, protocol.AgentStreamEvent{
			Kind:   protocol.AgentEventStatus,
			Status: getString(obj, "status", "message"),
		})
		return out

	case "turn_done", "result", "done":
		p.sawTurnDone = true
		stats := firstNonNilMap(getMap(obj, "usage"), getMap(obj, "stats"))
		dur := getInt64(obj, "duration_ms")
		if dur == 0 {
			dur = getInt64(stats, "duration_ms")
		}
		ev := protocol.AgentStreamEvent{
			Kind:           protocol.AgentEventTurnDone,
			ConversationID: p.conversationID,
			Model:          getString(obj, "model"),
			DurationMs:     dur,
			InputTokens:    firstNonZero(getInt(obj, "input_tokens"), getInt(stats, "input_tokens")),
			OutputTokens:   firstNonZero(getInt(obj, "output_tokens"), getInt(stats, "output_tokens")),
		}
		if getBool(obj, "is_error") || strings.EqualFold(getString(obj, "status"), "error") || hasErrorField(obj) {
			errMsg := extractErrorMessage(obj)
			ev.Error = errMsg
			out = append(out, protocol.AgentStreamEvent{
				Kind:  protocol.AgentEventError,
				Error: errMsg,
			})
		}
		out = append(out, ev)
		return out

	case "error":
		out = append(out, protocol.AgentStreamEvent{
			Kind:  protocol.AgentEventError,
			Error: extractErrorMessage(obj),
		})
		return out
	}

	if text := getString(obj, "text_delta", "text", "delta", "content"); text != "" {
		out = append(out, protocol.AgentStreamEvent{
			Kind: protocol.AgentEventTextDelta,
			Text: text,
		})
	}
	return out
}

func (p *StreamParser) parseAgyToolInfo(info map[string]any) []protocol.AgentStreamEvent {
	id := getString(info, "tool_id", "id")
	name := getString(info, "tool_name", "name")
	summary := getString(info, "tool_summary", "summary")
	if summary == "" {
		summary = summarizeAny(firstNonNil(info["input"], info["parameters"], info["args"]))
	}
	output := extractContentText(firstNonNil(info["tool_output"], info["output"], info["result"]))
	status := strings.ToLower(getString(info, "status", "state"))
	switch status {
	case "completed", "done", "success", "succeeded", "failed", "error":
		success := status != "failed" && status != "error" && !getBool(info, "is_error")
		if s, ok := getOptionalBool(info, "tool_success", "success"); ok {
			success = s
		}
		var evs []protocol.AgentStreamEvent
		if id != "" && !p.seenToolStart[id] {
			p.seenToolStart[id] = true
			evs = append(evs, protocol.AgentStreamEvent{
				Kind:        protocol.AgentEventToolStart,
				ToolID:      id,
				ToolName:    name,
				ToolSummary: summary,
			})
		}
		evs = append(evs, protocol.AgentStreamEvent{
			Kind:        protocol.AgentEventToolEnd,
			ToolID:      id,
			ToolName:    name,
			ToolSummary: summary,
			ToolOutput:  output,
			ToolSuccess: boolPtr(success),
		})
		return evs
	case "running", "in_progress", "pending", "started", "":
		if id != "" && p.seenToolStart[id] {
			return []protocol.AgentStreamEvent{{
				Kind:        protocol.AgentEventToolUpdate,
				ToolID:      id,
				ToolName:    name,
				ToolSummary: summary,
				ToolOutput:  output,
			}}
		}
		if id != "" {
			p.seenToolStart[id] = true
		}
		return []protocol.AgentStreamEvent{{
			Kind:        protocol.AgentEventToolStart,
			ToolID:      id,
			ToolName:    name,
			ToolSummary: summary,
		}}
	default:
		return []protocol.AgentStreamEvent{{
			Kind:        protocol.AgentEventToolUpdate,
			ToolID:      id,
			ToolName:    name,
			ToolSummary: summary,
			ToolOutput:  output,
		}}
	}
}

func (p *StreamParser) parseGenericJSON(obj map[string]any, rawLine string) []protocol.AgentStreamEvent {
	if evType := getString(obj, "type"); evType != "" {
		if events := p.parseAgy(obj); len(events) > 0 {
			return events
		}
	}
	if text := getString(obj, "text", "delta", "content", "message"); text != "" {
		return []protocol.AgentStreamEvent{{
			Kind: protocol.AgentEventTextDelta,
			Text: text,
		}}
	}
	return []protocol.AgentStreamEvent{{
		Kind: protocol.AgentEventTextDelta,
		Text: rawLine + "\n",
	}}
}
