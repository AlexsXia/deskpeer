package agentcli

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"syngnat.top/deskpeer/internal/protocol"
)

var ErrNoReviewerAvailable = errors.New("no enabled stream-capable reviewer Agent CLI is available")

// BuildHandoffPrompt packages structured workspace, diff, summary, and error
// context for handing off a task to another Agent CLI.
func BuildHandoffPrompt(sourceAgentID, sourceTitle, sourceSummary, userNote string, diff protocol.AgentGitDiff, lastError string) string {
	var b strings.Builder
	b.WriteString("[Agent Handoff Context]\n")
	if strings.TrimSpace(sourceAgentID) != "" {
		fmt.Fprintf(&b, "Previous agent: %s\n", strings.TrimSpace(sourceAgentID))
	}
	if strings.TrimSpace(sourceTitle) != "" {
		fmt.Fprintf(&b, "Original task: %s\n", strings.TrimSpace(sourceTitle))
	}
	if strings.TrimSpace(sourceSummary) != "" {
		fmt.Fprintf(&b, "\nRecent progress summary:\n%s\n", truncateUTF8(strings.TrimSpace(sourceSummary), 4000))
	}
	if strings.TrimSpace(lastError) != "" {
		fmt.Fprintf(&b, "\nRecent error:\n%s\n", truncateUTF8(strings.TrimSpace(lastError), 1500))
	}
	if diff.IsGitRepo && len(diff.Files) > 0 {
		fmt.Fprintf(&b, "\nCurrent Git diff (%d files, +%d/-%d):\n", diff.TotalFiles, diff.TotalAdditions, diff.TotalDeletions)
		for i, f := range diff.Files {
			if i >= 20 {
				fmt.Fprintf(&b, "- ... and %d more files\n", len(diff.Files)-20)
				break
			}
			fmt.Fprintf(&b, "- [%s] %s (+%d/-%d)\n", f.Status, f.Path, f.Additions, f.Deletions)
		}
	}
	if strings.TrimSpace(userNote) != "" {
		fmt.Fprintf(&b, "\nUser instruction:\n%s\n", strings.TrimSpace(userNote))
	} else {
		b.WriteString("\nPlease inspect the current workspace state and continue this task.\n")
	}
	return truncateUTF8(strings.TrimSpace(b.String()), 24*1024)
}

// PickCrossReviewAgent selects an enabled stream-capable Agent CLI for
// adversarial cross-review, preferring a distinct CLI from sourceAgentID.
func PickCrossReviewAgent(detected []DetectedAgent, requestedID, sourceAgentID string) (DetectedAgent, error) {
	req := strings.TrimSpace(requestedID)
	if req != "" {
		ag, err := ResolveEnabledAgent(detected, req)
		if err != nil {
			return DetectedAgent{}, err
		}
		if !ag.SupportsStream {
			return DetectedAgent{}, ErrStreamNotSupported
		}
		return ag, nil
	}
	src := strings.ToLower(strings.TrimSpace(sourceAgentID))
	enabled := EnabledAvailableAgents(detected)
	for _, ag := range enabled {
		if ag.SupportsStream && strings.ToLower(ag.ID) != src {
			return ag, nil
		}
	}
	return DetectedAgent{}, ErrNoReviewerAvailable
}

// BuildCrossReviewPrompt constructs a read-only adversarial code review prompt
// over the current workspace Git diff.
func BuildCrossReviewPrompt(diff protocol.AgentGitDiff, focusNote string) string {
	var b strings.Builder
	b.WriteString("Perform a strict, adversarial read-only code review of the current workspace Git changes.\n")
	b.WriteString("Do NOT modify any files. Focus on correctness, security, concurrency, edge cases, and regressions.\n")
	if strings.TrimSpace(focusNote) != "" {
		fmt.Fprintf(&b, "Additional focus: %s\n", strings.TrimSpace(focusNote))
	}
	b.WriteString("\nRespond with a single JSON object matching this schema:\n")
	b.WriteString(`{"summary":"concise overall assessment","findings":[{"id":"f1","severity":"critical|high|medium|low|info","file":"relative/path","line":1,"title":"short title","detail":"why it is an issue","suggestion":"concrete fix"}]}`)
	b.WriteString("\n\nChanged files summary:\n")
	if len(diff.Files) == 0 {
		b.WriteString("(No uncommitted changes detected; inspect git status/HEAD if needed.)\n")
		return b.String()
	}
	for i, f := range diff.Files {
		if i >= 25 {
			fmt.Fprintf(&b, "... and %d more files\n", len(diff.Files)-25)
			break
		}
		fmt.Fprintf(&b, "\n### [%s] %s (+%d/-%d)\n", f.Status, f.Path, f.Additions, f.Deletions)
		for _, h := range f.Hunks {
			if b.Len() > 26*1024 {
				break
			}
			b.WriteString(h.Header + "\n")
			for _, l := range h.Lines {
				if b.Len() > 26*1024 {
					break
				}
				b.WriteString(l + "\n")
			}
		}
	}
	return truncateUTF8(b.String(), 28*1024)
}

type rawReviewJSON struct {
	Summary  string                        `json:"summary"`
	Findings []protocol.AgentReviewFinding `json:"findings"`
}

const maxReviewFindings = 30

// ParseReviewResult extracts structured findings from reviewer CLI output,
// falling back gracefully to line-based summary extraction if non-JSON.
func ParseReviewResult(reviewer DetectedAgent, rawOutput string, durationMs int64) protocol.AgentReviewResult {
	trimmed := strings.TrimSpace(rawOutput)
	res := protocol.AgentReviewResult{
		ReviewerAgentID:   reviewer.ID,
		ReviewerAgentName: reviewer.Name,
		RawOutput:         truncateUTF8(trimmed, 4096),
		DurationMs:        durationMs,
	}
	if trimmed == "" {
		res.Summary = "No review output produced."
		return res
	}

	if parsed, ok := tryExtractReviewJSON(trimmed); ok {
		res.Summary = truncateUTF8(strings.TrimSpace(parsed.Summary), 1000)
		for i, f := range parsed.Findings {
			if len(res.Findings) >= maxReviewFindings {
				break
			}
			f.ID = strings.TrimSpace(f.ID)
			if f.ID == "" {
				f.ID = fmt.Sprintf("finding-%d", i+1)
			}
			f.Severity = normalizeReviewSeverity(f.Severity)
			f.Title = truncateUTF8(strings.TrimSpace(f.Title), 160)
			f.Detail = truncateUTF8(strings.TrimSpace(f.Detail), 600)
			f.Suggestion = truncateUTF8(strings.TrimSpace(f.Suggestion), 400)
			if f.Title == "" {
				f.Title = truncateUTF8(f.Detail, 120)
			}
			res.Findings = append(res.Findings, f)
		}
		if res.Summary == "" {
			res.Summary = fmt.Sprintf("%d finding(s) reported by %s", len(res.Findings), reviewer.Name)
		}
		return res
	}

	// Fallback: treat bullet points or paragraphs as structured info/medium findings.
	lines := strings.Split(strings.ReplaceAll(trimmed, "\r\n", "\n"), "\n")
	for _, line := range lines {
		l := strings.TrimSpace(line)
		if l == "" || strings.HasPrefix(l, "```") {
			continue
		}
		if res.Summary == "" {
			res.Summary = truncateUTF8(l, 240)
		}
		if strings.HasPrefix(l, "- ") || strings.HasPrefix(l, "* ") {
			item := strings.TrimSpace(l[2:])
			if item != "" && len(res.Findings) < 20 {
				res.Findings = append(res.Findings, protocol.AgentReviewFinding{
					ID:       fmt.Sprintf("finding-%d", len(res.Findings)+1),
					Severity: protocol.AgentReviewSeverityMedium,
					Title:    truncateUTF8(item, 120),
					Detail:   item,
				})
			}
		}
	}
	if res.Summary == "" {
		res.Summary = truncateUTF8(trimmed, 240)
	}
	return res
}

func tryExtractReviewJSON(raw string) (rawReviewJSON, bool) {
	candidates := []string{raw}
	if start := strings.Index(raw, "```json"); start >= 0 {
		sub := raw[start+7:]
		if end := strings.Index(sub, "```"); end >= 0 {
			candidates = append([]string{strings.TrimSpace(sub[:end])}, candidates...)
		}
	}
	if firstBrace := strings.IndexByte(raw, '{'); firstBrace >= 0 {
		if lastBrace := strings.LastIndexByte(raw, '}'); lastBrace > firstBrace {
			candidates = append(candidates, raw[firstBrace:lastBrace+1])
		}
	}
	for _, c := range candidates {
		var out rawReviewJSON
		if err := json.Unmarshal([]byte(c), &out); err == nil && (out.Summary != "" || len(out.Findings) > 0) {
			return out, true
		}
	}
	return rawReviewJSON{}, false
}

func normalizeReviewSeverity(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case protocol.AgentReviewSeverityCritical:
		return protocol.AgentReviewSeverityCritical
	case protocol.AgentReviewSeverityHigh:
		return protocol.AgentReviewSeverityHigh
	case protocol.AgentReviewSeverityLow:
		return protocol.AgentReviewSeverityLow
	case protocol.AgentReviewSeverityInfo:
		return protocol.AgentReviewSeverityInfo
	default:
		return protocol.AgentReviewSeverityMedium
	}
}
