package agentcli

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"syngnat.top/deskpeer/internal/protocol"
)

func parseAgyErrorLine(line string) string {
	const prefix = "AGY_ERROR:"
	idx := strings.Index(line, prefix)
	if idx < 0 {
		return ""
	}
	rawJSON := strings.TrimSpace(line[idx+len(prefix):])
	if !strings.HasPrefix(rawJSON, "{") {
		return rawJSON
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(rawJSON), &obj); err != nil {
		return rawJSON
	}
	if msg := getString(obj, "short_error", "message", "error", "reason"); msg != "" {
		return msg
	}
	return rawJSON
}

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
			text = extractContentText(obj["content"])
		}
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
		var out []protocol.AgentStreamEvent
		if !p.emittedText {
			if finalText := getString(obj, "result", "response"); finalText != "" {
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

func getDurationMs(m map[string]any) int64 {
	if m == nil {
		return 0
	}
	if ms := getInt64(m, "duration_ms"); ms > 0 {
		return ms
	}
	if raw, ok := m["duration_seconds"]; ok && raw != nil {
		switch v := raw.(type) {
		case float64:
			if v > 0 {
				return int64(math.Round(v * 1000))
			}
		case int64:
			if v > 0 {
				return v * 1000
			}
		case int:
			if v > 0 {
				return int64(v) * 1000
			}
		}
	}
	return 0
}

func (p *StreamParser) parseAgy(obj map[string]any) []protocol.AgentStreamEvent {
	evType := strings.ToLower(getString(obj, "type", "event"))
	payload := obj
	hasNested := false
	switch evType {
	case "init", "session_init":
		if nested := getMap(obj, "init"); nested != nil {
			payload = nested
			hasNested = true
		}
	case "step_update":
		if nested := getMap(obj, "step_update"); nested != nil {
			payload = nested
			hasNested = true
		}
	case "result", "turn_done", "done":
		if nested := getMap(obj, "result"); nested != nil {
			payload = nested
			hasNested = true
		}
	case "error":
		if nested := getMap(obj, "error"); nested != nil {
			payload = nested
			hasNested = true
		}
	}

	cid := getString(obj, "conversation_id", "session_id", "thread_id")
	if cid == "" && hasNested {
		cid = getString(payload, "conversation_id", "session_id", "thread_id")
	}
	var out []protocol.AgentStreamEvent
	if cid != "" {
		_, changed := p.captureConversationID(cid)
		if changed && evType != "init" && evType != "session_init" && evType != "system" && evType != "result" && evType != "turn_done" && evType != "done" {
			model := getString(obj, "model")
			if model == "" && hasNested {
				model = getString(payload, "model")
			}
			out = append(out, protocol.AgentStreamEvent{
				Kind:           protocol.AgentEventSessionInit,
				ConversationID: cid,
				Model:          model,
			})
		}
	}

	switch evType {
	case "init", "session_init", "system":
		subtype := strings.ToLower(getString(obj, "subtype"))
		if evType == "system" && subtype != "" && subtype != "init" {
			return nil
		}
		model := getString(obj, "model")
		if model == "" && hasNested {
			model = getString(payload, "model")
		}
		return []protocol.AgentStreamEvent{{
			Kind:           protocol.AgentEventSessionInit,
			ConversationID: p.conversationID,
			Model:          model,
		}}

	case "stream_event":
		if inner := getMap(obj, "event"); inner != nil {
			return append(out, p.parseClaudeStreamEvent(inner)...)
		}
		return out

	case "user":
		if getMap(obj, "message") != nil {
			return append(out, p.parseClaude(obj)...)
		}
		return out

	case "step_update":
		stepType := strings.ToLower(getString(payload, "step_type"))
		if stepType == "user_input" {
			return out
		}
		if thinking := getString(payload, "thinking_delta", "thinking", "thought"); thinking != "" {
			out = append(out, protocol.AgentStreamEvent{
				Kind: protocol.AgentEventThinkingDelta,
				Text: thinking,
			})
		}
		if text := getString(payload, "text_delta", "text", "delta"); text != "" {
			out = append(out, protocol.AgentStreamEvent{
				Kind: protocol.AgentEventTextDelta,
				Text: text,
			})
		}
		if toolInfo := getMap(payload, "tool_info"); toolInfo != nil {
			fallbackID := ""
			if stepIdx, ok := getOptionalInt(payload, "step_index"); ok {
				fallbackID = fmt.Sprintf("step-%d", stepIdx)
			}
			fallbackName := getString(payload, "tool_name")
			fallbackState := getString(payload, "state", "status")
			out = append(out, p.parseAgyToolInfoWithMeta(toolInfo, fallbackID, fallbackName, fallbackState)...)
		}
		if len(out) == 0 && stepType != "agent_response" {
			if status := getString(payload, "status", "message"); status != "" {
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
		if evType == "assistant" && getMap(obj, "message") != nil {
			return append(out, p.parseClaude(obj)...)
		}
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
		stats := firstNonNilMap(getMap(payload, "usage"), getMap(payload, "stats"), getMap(obj, "usage"), getMap(obj, "stats"))
		dur := getDurationMs(payload)
		if dur == 0 {
			dur = getDurationMs(stats)
		}
		if dur == 0 && hasNested {
			dur = getDurationMs(obj)
		}
		model := getString(payload, "model")
		if model == "" && hasNested {
			model = getString(obj, "model")
		}
		ev := protocol.AgentStreamEvent{
			Kind:           protocol.AgentEventTurnDone,
			ConversationID: p.conversationID,
			Model:          model,
			DurationMs:     dur,
			InputTokens:    firstNonZero(getInt(payload, "input_tokens"), getInt(stats, "input_tokens")),
			OutputTokens:   firstNonZero(getInt(payload, "output_tokens"), getInt(stats, "output_tokens")),
		}
		resStatus := strings.ToLower(getString(payload, "status"))
		if getBool(payload, "is_error") || resStatus == "error" || resStatus == "failed" || hasErrorField(payload) {
			errMsg := extractErrorMessage(payload)
			ev.Error = errMsg
			out = append(out, protocol.AgentStreamEvent{
				Kind:  protocol.AgentEventError,
				Error: errMsg,
			})
		} else if !p.emittedText {
			if finalText := getString(payload, "result", "response", "text"); finalText != "" {
				out = append(out, protocol.AgentStreamEvent{
					Kind: protocol.AgentEventTextDelta,
					Text: finalText,
				})
			}
		}
		out = append(out, ev)
		return out

	case "error":
		out = append(out, protocol.AgentStreamEvent{
			Kind:  protocol.AgentEventError,
			Error: extractErrorMessage(payload),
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
	return p.parseAgyToolInfoWithMeta(info, "", "", "")
}

func (p *StreamParser) parseAgyToolInfoWithMeta(info map[string]any, fallbackID, fallbackName, fallbackState string) []protocol.AgentStreamEvent {
	id := getString(info, "tool_id", "id")
	if id == "" {
		id = fallbackID
	}
	name := getString(info, "tool_name", "name")
	if name == "" {
		name = fallbackName
	}
	summary := getString(info, "tool_summary", "summary")
	if summary == "" {
		summary = summarizeAny(firstNonNil(info["input"], info["parameters"], info["args"]))
	}
	output := extractContentText(firstNonNil(info["tool_output"], info["output"], info["result"]))
	status := strings.ToLower(getString(info, "status", "state"))
	if status == "" {
		status = strings.ToLower(strings.TrimSpace(fallbackState))
	}
	switch status {
	case "completed", "done", "success", "succeeded", "failed", "error":
		success := status != "failed" && status != "error" && !getBool(info, "is_error") && !hasErrorField(info)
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
	case "active", "running", "in_progress", "pending", "started", "":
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
