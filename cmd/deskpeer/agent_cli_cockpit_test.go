package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/filetransfer"
	"syngnat.top/deskpeer/internal/protocol"
)

func newTestCockpitSession(t *testing.T, locale string, appAppearance int) (*app, *controllerSession, func(), *[]protocol.AgentMessage, *sync.Mutex) {
	t.Helper()
	setupSettingsTestLocale(t, locale)
	isolateThemeHooksForTest(t)

	a, drain := makeTestAppWithUpdateQueue(t, appAppearance)
	cs := &controllerSession{
		app:                    a,
		targetID:               "dev-host-1",
		targetName:             "Dev Mac",
		targetPlatform:         "darwin",
		agent:                  newSessionAgentStateForKind(protocol.SessionKindAgent),
		heldKeys:               make(map[heldKey]bool),
		suppressedShortcutKeys: make(map[uint32]bool),
		done:                   make(chan struct{}),
	}
	cs.mediaConnected.Store(true)
	a.session = cs

	var mu sync.Mutex
	var sent []protocol.AgentMessage
	cs.agent.sendFn = func(msg protocol.AgentMessage) error {
		mu.Lock()
		sent = append(sent, msg)
		mu.Unlock()
		return nil
	}

	catWire, _ := protocol.MarshalAgentMessage(protocol.AgentMessage{
		Type: protocol.AgentMsgCatalog,
		Catalog: &protocol.AgentCatalog{
			DefaultAgentID:        "codex",
			DefaultCwd:            "/workspace/deskpeer",
			AllowedRoots:          []string{"/workspace/deskpeer"},
			DefaultApprovalPolicy: protocol.AgentApprovalPolicyBalanced,
			SupportsSnapshot:      true,
			SupportsTasks:         true,
			Agents: []protocol.AgentDescriptor{
				{ID: "codex", Name: "Codex CLI", Available: true, SupportsStream: true, SupportsPty: true, Modes: []string{"approve-for-me"}, DefaultMode: "approve-for-me"},
				{ID: "claude", Name: "Claude Code", Available: true, SupportsStream: true, SupportsPty: true},
			},
			ActiveTasks: []protocol.AgentTaskSummary{
				{TaskID: "task-bg-1", AgentID: "codex", AgentName: "Codex CLI", Cwd: "/workspace/deskpeer", Title: "Refactor auth", Status: protocol.AgentTaskStatusRunning, LastSeq: 12},
				{TaskID: "task-bg-2", AgentID: "claude", AgentName: "Claude Code", Cwd: "/workspace/deskpeer", Title: "Fix tests", Status: protocol.AgentTaskStatusDone, ChangedFiles: 3, LastSeq: 8},
			},
		},
	})
	cs.handleAgentMessage(catWire)
	drain()
	return a, cs, drain, &sent, &mu
}

func makeTinyPNGBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestAgentCockpitHelpersAndMenus(t *testing.T) {
	refs := uibridge.ExtractFileRefs("Updated cmd/deskpeer/session_agent.go:42 and docs/architecture.md; ignore https://example.com/a.go")
	if len(refs) != 2 {
		t.Fatalf("expected 2 file refs, got %+v", refs)
	}
	if refs[0].Path != "cmd/deskpeer/session_agent.go" || refs[0].Line != 42 {
		t.Fatalf("unexpected first ref: %+v", refs[0])
	}

	cmds := uibridge.FilterSlashCommands("/di", nil)
	if len(cmds) != 1 || cmds[0].Command != "/diff" {
		t.Fatalf("expected /diff slash match, got %+v", cmds)
	}

	q, active := uibridge.ExtractAtQuery("inspect @session_ag")
	if !active || q != "session_ag" {
		t.Fatalf("expected active @ query 'session_ag', got %q (%v)", q, active)
	}
	completed := uibridge.ApplyAtCompletion("inspect @session_ag", "cmd/deskpeer/session_agent.go")
	if completed != "inspect @cmd/deskpeer/session_agent.go " {
		t.Fatalf("unexpected @ completion: %q", completed)
	}
}

func TestAgentCockpitSixPillarsN4And12TENAndZH(t *testing.T) {
	for _, tc := range []struct {
		locale      string
		appearance  int
		wantDiff    string
		wantUndo    string
		wantApprove string
	}{
		{"en", appearanceLight, "Workspace Diff", "Undo Turn", "Approve Once"},
		{"zh-Hans", appearanceDark, "工作区变更", "撤销本轮", "仅本次允许"},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			a, cs, drain, sent, mu := newTestCockpitSession(t, tc.locale, tc.appearance)

			// Pillar 3: Policy selector + run
			cs.selectApprovalPolicy(protocol.AgentApprovalPolicyStrict)
			if !cs.submitAgentDraft("fix bug in cmd/deskpeer/session_agent.go:10") {
				t.Fatal("submitAgentDraft failed")
			}
			drain()

			mu.Lock()
			var runID string
			for _, m := range *sent {
				if m.Type == protocol.AgentMsgRun {
					runID = m.RunID
					if m.ApprovalPolicy != protocol.AgentApprovalPolicyStrict {
						mu.Unlock()
						t.Fatalf("expected strict policy on run, got %q", m.ApprovalPolicy)
					}
				}
			}
			mu.Unlock()

			// Pillar 1 & 3: Stream tools, approval_request, turn_done with checkpoint + artifacts
			for _, ev := range []protocol.AgentStreamEvent{
				{Kind: protocol.AgentEventToolStart, ToolID: "t1", ToolName: "Read", ToolSummary: "session_agent.go", Seq: 1},
				{Kind: protocol.AgentEventToolEnd, ToolID: "t1", ToolName: "Read", Seq: 2},
				{Kind: protocol.AgentEventApprovalRequest, Seq: 3, Approval: &protocol.AgentApprovalRequest{
					ID: "ap-1", Action: "shell", Title: "Run rm -rf build", Detail: "rm -rf build", Risk: "high",
				}},
				{Kind: protocol.AgentEventTextDelta, Text: "Fixed cmd/deskpeer/session_agent.go:42 cleanly.", Seq: 4},
				{Kind: protocol.AgentEventTurnDone, Seq: 5, CheckpointID: "cp-1", ChangedFiles: 2, Additions: 10, Deletions: 3,
					Artifacts: []protocol.AgentArtifact{{ID: "art-1", Name: "report.png", IsImage: true, Size: 1024, Kind: "output"}}},
			} {
				e := ev
				w, _ := protocol.MarshalAgentMessage(protocol.AgentMessage{Type: protocol.AgentMsgEvent, RunID: runID, Event: &e})
				cs.handleAgentMessage(w)
			}
			drain()

			// Render N4 chat with approval card, checkpoint, artifact, file ref
			a.accountPrefs.ThemePreset = PresetIDN4
			ttN4 := ui.NewTester(func(c *ui.Context) {
				drain()
				a.renderN4SessionView(c)
			}, 1200, 800)
			if !ttN4.HasText(tc.wantApprove) {
				t.Fatalf("N4 missing approval button %q; texts=%v", tc.wantApprove, ttN4.Texts())
			}
			if !ttN4.HasText(tc.wantUndo) {
				t.Fatalf("N4 missing checkpoint undo %q; texts=%v", tc.wantUndo, ttN4.Texts())
			}

			// Render 12T chat before approval decision so Approve Once button is also verified in 12T
			a.accountPrefs.ThemePreset = "12t"
			tt12TPre := ui.NewTester(func(c *ui.Context) {
				drain()
				a.sessionView(c)
			}, 1200, 800)
			if !tt12TPre.HasText(tc.wantApprove) || !tt12TPre.HasText(tc.wantUndo) {
				t.Fatalf("12T missing approval/undo (%q / %q); texts=%v", tc.wantApprove, tc.wantUndo, tt12TPre.Texts())
			}

			// Approve once -> sends approval_decision
			cs.submitApprovalDecision(runID, runID, "ap-1", protocol.AgentApprovalAllowOnce)
			drain()

			// Pillar 2: Peek Host snapshot + SHA-256 verification + Attach to Prompt
			pngBytes := makeTinyPNGBytes(t)
			sum := sha256.Sum256(pngBytes)
			cs.captureHostSnapshot()
			metaW, _ := protocol.MarshalAgentMessage(protocol.AgentMessage{
				Type: protocol.AgentMsgArtifactMeta, ArtifactID: "snap-1",
				Artifact:   &protocol.AgentArtifact{ID: "snap-1", Name: "host.png", MimeType: "image/png", Size: int64(len(pngBytes)), IsImage: true, Kind: "snapshot", Width: 2, Height: 2, AttachmentID: "att-snap-1"},
				Attachment: &protocol.AgentAttachment{ID: "att-snap-1", Name: "host.png", MimeType: "image/png", Size: int64(len(pngBytes)), IsImage: true},
			})
			chunkW, _ := protocol.MarshalAgentMessage(protocol.AgentMessage{
				Type: protocol.AgentMsgArtifactChunk, ArtifactID: "snap-1", Data: protocol.EncodeAgentArtifactData(pngBytes),
			})
			doneW, _ := protocol.MarshalAgentMessage(protocol.AgentMessage{
				Type: protocol.AgentMsgArtifactDone, ArtifactID: "snap-1", Sha256: hex.EncodeToString(sum[:]), Size: int64(len(pngBytes)),
			})
			cs.handleAgentMessage(metaW)
			cs.handleAgentMessage(chunkW)
			cs.handleAgentMessage(doneW)
			cs.attachSnapshotToPrompt("snap-1")
			drain()
			if len(cs.agentSnapshot().PendingAttachments) != 1 {
				t.Fatalf("expected snapshot attached to prompt")
			}

			// Pillar 1: Open Diff drawer & render in N4 + 12T
			cs.openAgentDiffDrawer()
			diffW, _ := protocol.MarshalAgentMessage(protocol.AgentMessage{
				Type: protocol.AgentMsgGitDiffResult,
				GitDiff: &protocol.AgentGitDiff{
					IsGitRepo: true, Branch: "main", TotalFiles: 1, TotalAdditions: 2, TotalDeletions: 1,
					Files: []protocol.AgentGitFileDiff{{
						Path: "main.go", Status: "M", Additions: 2, Deletions: 1,
						Hunks: []protocol.AgentGitDiffHunk{{Header: "@@ -1,2 +1,3 @@", Lines: []string{"-old", "+new"}}},
					}},
				},
			})
			cs.handleAgentMessage(diffW)
			drain()

			ttN4Diff := ui.NewTester(func(c *ui.Context) {
				drain()
				a.renderN4SessionView(c)
			}, 1200, 800)
			if !ttN4Diff.HasText(tc.wantDiff) || !ttN4Diff.HasText("main.go") {
				t.Fatalf("N4 diff drawer missing %q or main.go; texts=%v", tc.wantDiff, ttN4Diff.Texts())
			}

			a.accountPrefs.ThemePreset = "12t"
			tt12T := ui.NewTester(func(c *ui.Context) {
				drain()
				a.sessionView(c)
			}, 1200, 800)
			if !tt12T.HasText(tc.wantDiff) || !tt12T.HasText("main.go") {
				t.Fatalf("12T missing cockpit diff UI (%q); texts=%v", tc.wantDiff, tt12T.Texts())
			}

			// Pillar 4 & 5: Tasks subscribe (initial SinceSeq=0, then after TaskSubscribed LastSeq=12 -> reconnect SinceSeq=12) & Cross-review
			cs.subscribeAgentTask("task-bg-1")
			subW, _ := protocol.MarshalAgentMessage(protocol.AgentMessage{
				Type: protocol.AgentMsgTaskSubscribed, TaskID: "task-bg-1", LastSeq: 12,
			})
			cs.handleAgentMessage(subW)
			cs.subscribeAgentTask("task-bg-1")
			cs.runAgentCrossReview("claude")
			revW, _ := protocol.MarshalAgentMessage(protocol.AgentMessage{
				Type: protocol.AgentMsgReviewResult,
				Review: &protocol.AgentReviewResult{
					ReviewerAgentID: "claude", ReviewerAgentName: "Claude Code", Summary: "1 issue",
					Findings: []protocol.AgentReviewFinding{{ID: "f1", Severity: "high", File: "main.go", Line: 10, Title: "Nil check"}},
				},
			})
			cs.handleAgentMessage(revW)
			drain()
			if len(cs.agentSnapshot().Cockpit.Review.Findings) != 1 {
				t.Fatalf("expected 1 cross-review finding")
			}

			mu.Lock()
			var hasSub, hasApproval, hasReview bool
			for _, m := range *sent {
				switch m.Type {
				case protocol.AgentMsgTaskSubscribe:
					hasSub = m.SinceSeq == 12
				case protocol.AgentMsgApprovalDecision:
					hasApproval = m.ApprovalID == "ap-1" && m.Decision == protocol.AgentApprovalAllowOnce
				case protocol.AgentMsgCrossReview:
					hasReview = m.AgentID == "claude"
				}
			}
			mu.Unlock()
			if !hasSub || !hasApproval || !hasReview {
				t.Fatalf("missing expected outgoing messages: sub=%v approval=%v review=%v", hasSub, hasApproval, hasReview)
			}
		})
	}
}

func TestAgentEscalationPropagatesInitialCwd(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)
	a, _ := makeTestAppWithUpdateQueue(t, appearanceLight)
	a.user = client.User{ID: "u-1"}

	// Test FSMsgHello prefers msg.Path when initial_cwd is provided
	csFiles := &controllerSession{
		app:     a,
		fileMgr: newSessionFileManager(true),
		done:    make(chan struct{}),
	}
	csFiles.fileMgr.initialCwd = "/workspace/repo"
	helloBytes, _ := filetransfer.EncodeFSMessage(filetransfer.FSMessage{
		Type: filetransfer.FSMsgHello,
		OK:   true,
		Path: "/workspace/repo",
	})
	csFiles.handleFSMessage(helloBytes)
	listBytes, _ := filetransfer.EncodeFSMessage(filetransfer.FSMessage{
		Type: filetransfer.FSMsgList,
		OK:   true,
		Path: "/workspace/repo",
	})
	csFiles.handleFSMessage(listBytes)
	csFiles.fileMgr.mu.Lock()
	gotRemotePath := csFiles.fileMgr.remote.currentPath
	csFiles.fileMgr.mu.Unlock()
	if gotRemotePath != "/workspace/repo" {
		t.Fatalf("expected remote currentPath to honor initial_cwd, got %q", gotRemotePath)
	}

	// Test TerminalMsgOpen sends desiredCwd
	csTerm := &controllerSession{
		app:  a,
		term: newSessionTerminalStateForKind(protocol.SessionKindShell, ""),
		done: make(chan struct{}),
	}
	csTerm.term.desiredCwd = "/workspace/repo"
	var openedMsg protocol.TerminalMessage
	csTerm.term.sendFn = func(msg protocol.TerminalMessage) error {
		openedMsg = msg
		return nil
	}
	csTerm.openRemoteTerminal()
	if openedMsg.Type != protocol.TerminalMsgOpen || openedMsg.Cwd != "/workspace/repo" {
		t.Fatalf("expected TerminalMsgOpen with cwd=/workspace/repo, got %+v", openedMsg)
	}
	if !strings.EqualFold(openedMsg.Cwd, "/workspace/repo") {
		t.Fatalf("unexpected cwd: %q", openedMsg.Cwd)
	}
}

func TestAgentCockpitVerifierRegressionsAndNarrowLayout(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	a, drain := makeTestAppWithUpdateQueue(t, appearanceLight)
	cs := &controllerSession{
		app:                    a,
		targetID:               "dev-host-1",
		targetName:             "Dev Mac",
		targetPlatform:         "darwin",
		agent:                  newSessionAgentStateForKind(protocol.SessionKindAgent),
		heldKeys:               make(map[heldKey]bool),
		suppressedShortcutKeys: make(map[uint32]bool),
		done:                   make(chan struct{}),
	}
	cs.mediaConnected.Store(true)
	a.session = cs

	var mu sync.Mutex
	var sent []protocol.AgentMessage
	cs.agent.sendFn = func(msg protocol.AgentMessage) error {
		mu.Lock()
		sent = append(sent, msg)
		mu.Unlock()
		return nil
	}

	// 1. Host DefaultApprovalPolicy ("strict") is honored before user override
	catW, _ := protocol.MarshalAgentMessage(protocol.AgentMessage{
		Type: protocol.AgentMsgCatalog,
		Catalog: &protocol.AgentCatalog{
			DefaultAgentID:        "codex",
			DefaultCwd:            "/workspace/deskpeer",
			AllowedRoots:          []string{"/workspace/deskpeer"},
			DefaultApprovalPolicy: protocol.AgentApprovalPolicyStrict,
			Agents: []protocol.AgentDescriptor{
				{ID: "codex", Name: "Codex CLI", Available: true, SupportsStream: true, SupportsPty: true},
			},
		},
	})
	cs.handleAgentMessage(catW)
	drain()
	if got := cs.agentSnapshot().Cockpit.ApprovalPolicy; got != protocol.AgentApprovalPolicyStrict {
		t.Fatalf("expected host default approval policy strict, got %q", got)
	}

	// 2. /test Enter-submit slash command interception
	if !cs.submitAgentDraft("/test") {
		t.Fatal("submitAgentDraft(/test) returned false")
	}
	drain()
	mu.Lock()
	var testRunID string
	for _, m := range sent {
		if m.Type == protocol.AgentMsgRun && strings.Contains(m.Prompt, "project tests") {
			testRunID = m.RunID
		}
	}
	mu.Unlock()
	if testRunID == "" {
		t.Fatal("expected /test to trigger test run prompt")
	}

	// 3. Disconnect discards run, then task_subscribe un-discards and replays + hydrates PendingApproval
	cs.handleAgentChannelClosed()
	subW, _ := protocol.MarshalAgentMessage(protocol.AgentMessage{
		Type:    protocol.AgentMsgTaskSubscribed,
		TaskID:  testRunID,
		LastSeq: 4,
		Task: &protocol.AgentTaskSummary{
			TaskID:  testRunID,
			RunID:   testRunID,
			AgentID: "codex",
			Cwd:     "/workspace/deskpeer",
			Status:  protocol.AgentTaskStatusAwaitingApproval,
			PendingApproval: &protocol.AgentApprovalRequest{
				ID: "ap-replay-1", Action: "shell", Title: "Allow test run", Risk: "medium",
			},
		},
	})
	cs.handleAgentMessage(subW)
	replayEvW, _ := protocol.MarshalAgentMessage(protocol.AgentMessage{
		Type:   protocol.AgentMsgEvent,
		TaskID: testRunID,
		RunID:  testRunID,
		Seq:    5,
		Replay: true,
		Event:  &protocol.AgentStreamEvent{Kind: protocol.AgentEventTextDelta, Text: "Replayed output"},
	})
	cs.handleAgentMessage(replayEvW)
	doneW, _ := protocol.MarshalAgentMessage(protocol.AgentMessage{
		Type:   protocol.AgentMsgEvent,
		TaskID: testRunID,
		RunID:  testRunID,
		Seq:    6,
		Event: &protocol.AgentStreamEvent{
			Kind:      protocol.AgentEventTurnDone,
			Artifacts: []protocol.AgentArtifact{{ID: "art-out-1", Name: "trace.log", RelPath: "logs/trace.log", Size: 128}},
		},
	})
	cs.handleAgentMessage(doneW)
	drain()

	st := cs.agentSnapshot()
	lastMsg := st.Messages[len(st.Messages)-1]
	if !strings.Contains(lastMsg.Text, "Replayed output") || lastMsg.Approval == nil || lastMsg.Approval.ID != "ap-replay-1" {
		t.Fatalf("expected replayed text and hydrated approval, got text=%q approval=%+v", lastMsg.Text, lastMsg.Approval)
	}

	// 4. turn_done output artifact Preview seeds loading + sends RelPath
	cs.openArtifactPreview("art-out-1")
	drain()
	if prev := cs.agentSnapshot().Cockpit.PreviewArtifact; prev == nil || !prev.Loading || prev.RelPath != "logs/trace.log" {
		t.Fatalf("expected loading preview artifact with RelPath, got %+v", prev)
	}
	mu.Lock()
	var dlReq *protocol.AgentMessage
	for i := range sent {
		if sent[i].Type == protocol.AgentMsgDownloadArtifact && sent[i].ArtifactID == "art-out-1" {
			cp := sent[i]
			dlReq = &cp
		}
	}
	mu.Unlock()
	if dlReq == nil || dlReq.Path != "logs/trace.log" {
		t.Fatalf("expected download_artifact with RelPath logs/trace.log, got %+v", dlReq)
	}

	// 5. Narrow 1060x700 N4 layout: Disconnect button stays within x <= 1060
	a.accountPrefs.ThemePreset = PresetIDN4
	tt := ui.NewTester(func(c *ui.Context) {
		drain()
		a.renderN4SessionView(c)
	}, 1060, 700)
	rect, ok := tt.Find("Disconnect")
	if !ok {
		t.Fatalf("Disconnect button not found in 1060x700 N4 layout; texts=%v", tt.Texts())
	}
	if rect.X+rect.W > 1060 {
		t.Fatalf("Disconnect button overflows 1060px width: rect=%+v", rect)
	}
}
