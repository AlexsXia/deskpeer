package main

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/filetransfer"
	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
)

func TestFileTransferFourWaySelectorAndRequestIsolationClassicAndN4(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	a, drain := makeTestAppWithUpdateQueue(t, appearanceLight)
	a.user = client.User{ID: "u-1", Email: "dev@example.com"}
	a.devices = []client.Device{
		{ID: "dev-1", Name: "Workstation-01", Platform: "windows", Online: true, Role: "target"},
	}
	a.selected = "dev-1"

	// 1. N4 Devices Carousel 4-way selector
	a.accountPrefs.ThemePreset = PresetIDN4
	a.activeNav = navFleet
	a.fleetListView = false
	ttN4 := ui.NewTester(func(c *ui.Context) {
		drain()
		a.view(c)
	}, 1280, 820)
	if err := ttN4.Click("File Transfer"); err != nil {
		t.Fatalf("click File Transfer in N4 Carousel: %v", err)
	}
	ttN4.Frame()
	if a.connectSessionKind != 3 || a.selectedSessionKind() != protocol.SessionKindFiles {
		t.Fatalf("connectSessionKind=%d selectedSessionKind=%q, want 3/files", a.connectSessionKind, a.selectedSessionKind())
	}
	if !ttN4.HasText("Connect File Transfer") {
		t.Fatalf("N4 Carousel missing Connect File Transfer CTA; texts=%v", ttN4.Texts())
	}

	// 2. N4 Remote Code 4-way selector (decoupled from Devices tab)
	a.activeNav = navQuickConnect
	ttRC := ui.NewTester(func(c *ui.Context) {
		drain()
		a.view(c)
	}, 1280, 820)
	if a.selectedQuickConnectSessionKind() != protocol.SessionKindDesktop {
		t.Fatalf("Remote Code session kind must be decoupled from Devices tab, got %q", a.selectedQuickConnectSessionKind())
	}
	if err := ttRC.Click("File Transfer"); err != nil {
		t.Fatalf("click File Transfer in N4 Remote Code: %v", err)
	}
	ttRC.Frame()
	if a.quickConnectSessionKind != 3 || a.selectedQuickConnectSessionKind() != protocol.SessionKindFiles {
		t.Fatalf("quickConnectSessionKind=%d, want 3", a.quickConnectSessionKind)
	}
	if !ttRC.HasText("Connect File Transfer") {
		t.Fatalf("N4 Remote Code missing Connect File Transfer CTA; texts=%v", ttRC.Texts())
	}

	// 3. Classic Workbench hides desktop pre-connect channels for File Transfer
	a.accountPrefs.ThemePreset = "12t"
	a.activeNav = navWorkspace
	ttClassic := ui.NewTester(func(c *ui.Context) {
		drain()
		a.view(c)
	}, 1280, 820)
	if !ttClassic.HasText("Connect File Transfer") {
		t.Fatalf("Classic Workbench missing Connect File Transfer CTA; texts=%v", ttClassic.Texts())
	}
	if ttClassic.HasText("Pre-connect Channels") {
		t.Fatal("Classic Workbench must hide desktop Pre-connect Channels when File Transfer is selected")
	}

	// 4. Request isolation & legacy-host rejection
	sysP, micP := newSessionAudioPlayers(protocol.SessionKindFiles)
	if sysP != nil || micP != nil {
		t.Fatalf("File Transfer session must not allocate audio players; got (%v, %v)", sysP, micP)
	}
	cs := &controllerSession{
		app:                    a,
		targetName:             "Workstation-01",
		term:                   newSessionTerminalStateForKind(protocol.SessionKindFiles, ""),
		heldKeys:               make(map[heldKey]bool),
		suppressedShortcutKeys: make(map[uint32]bool),
		done:                   make(chan struct{}),
	}
	req := protocol.SessionRequestPayload{
		VideoCodecs: []protocol.VideoCodec{protocol.VideoCodecVP8},
		VideoCodec:  protocol.VideoCodecVP8,
	}
	cs.applySessionKindToRequest(protocol.SessionKindFiles, &req)
	if req.SessionKind != protocol.SessionKindFiles || len(req.VideoCodecs) != 0 || req.VideoCodec != "" {
		t.Fatalf("unexpected files SessionRequestPayload: %+v", req)
	}
	if req.RequestedPermissions == nil || *req.RequestedPermissions != protocol.FilesOnlyPermissions() {
		t.Fatalf("expected FilesOnlyPermissions, got %+v", req.RequestedPermissions)
	}
	cs.initDesktopBitmap()
	if cs.bitmap != nil {
		t.Fatal("File Transfer session must not allocate desktop video bitmap")
	}
	if !cs.setupOfferVideoCodecs(nil) {
		t.Fatal("File Transfer must skip video codec requirement")
	}
	if cs.applySessionAcceptPayload(protocol.SessionAcceptPayload{SessionKind: protocol.SessionKindDesktop}) {
		t.Fatal("File Transfer session must reject legacy desktop-only accept payload")
	}
	if !cs.applySessionAcceptPayload(protocol.SessionAcceptPayload{SessionKind: protocol.SessionKindFiles}) {
		t.Fatal("File Transfer session must accept matching SessionKindFiles accept payload")
	}
}

func waitForFileTestCond(t *testing.T, timeout time.Duration, cond func() bool, desc string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func TestSessionFileManagerLocalAndRemoteProtocolState(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	a, _ := makeTestAppWithUpdateQueue(t, appearanceLight)
	localDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(localDir, "report.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(localDir, "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}

	cs := &controllerSession{
		app:                    a,
		targetName:             "LinuxBox",
		term:                   newSessionTerminalStateForKind(protocol.SessionKindFiles, ""),
		heldKeys:               make(map[heldKey]bool),
		suppressedShortcutKeys: make(map[uint32]bool),
		done:                   make(chan struct{}),
	}
	fm := cs.ensureFileManager()
	cs.navigateFilePane("local", localDir)
	waitForFileTestCond(t, 2*time.Second, func() bool {
		snap := cs.fileManagerSnapshot()
		return !snap.Local.Loading && snap.Local.CurrentPath == localDir && len(snap.Local.Entries) == 2
	}, "local pane load")

	snap := cs.fileManagerSnapshot()
	if len(snap.Local.Entries) != 2 || !snap.Local.Entries[0].IsDir || snap.Local.Entries[0].Name != "alpha" {
		t.Fatalf("unexpected local entries: %+v", snap.Local.Entries)
	}

	// Filter
	cs.setFilePaneFilter("local", "report")
	snap = cs.fileManagerSnapshot()
	if len(snap.Local.Entries) != 1 || snap.Local.Entries[0].Name != "report.txt" {
		t.Fatalf("filtered entries = %+v", snap.Local.Entries)
	}
	cs.setFilePaneFilter("local", "")

	// Local mkdir via modal state machine
	cs.openFileManagerModal("mkdir", "local")
	cs.setFileManagerModalInput("created-dir")
	cs.submitFileManagerModal()
	createdPath := filepath.Join(localDir, "created-dir")
	waitForFileTestCond(t, 2*time.Second, func() bool {
		snap := cs.fileManagerSnapshot()
		if snap.Modal.Kind != "" || snap.Local.Loading {
			return false
		}
		info, err := os.Stat(createdPath)
		return err == nil && info.IsDir()
	}, "local mkdir")

	// Local rename via selection + modal
	cs.toggleFilePaneSelect("local", createdPath)
	cs.openFileManagerModal("rename", "local")
	cs.setFileManagerModalInput("renamed-dir")
	cs.submitFileManagerModal()
	renamedPath := filepath.Join(localDir, "renamed-dir")
	waitForFileTestCond(t, 2*time.Second, func() bool {
		snap := cs.fileManagerSnapshot()
		if snap.Modal.Kind != "" || snap.Local.Loading {
			return false
		}
		_, err := os.Stat(renamedPath)
		return err == nil
	}, "local rename")

	// Local delete via selection + modal
	cs.toggleFilePaneSelect("local", renamedPath)
	cs.openFileManagerModal("delete", "local")
	cs.submitFileManagerModal()
	waitForFileTestCond(t, 2*time.Second, func() bool {
		snap := cs.fileManagerSnapshot()
		if snap.Modal.Kind != "" || snap.Local.Loading {
			return false
		}
		_, err := os.Stat(renamedPath)
		return os.IsNotExist(err)
	}, "local delete")

	// Remote hello + chunked list reassembly
	helloRaw, _ := json.Marshal(filetransfer.FSMessage{
		Type:        filetransfer.FSMsgHello,
		OK:          true,
		Platform:    "windows",
		DeviceName:  "WIN-HOST",
		Separator:   `\`,
		HomeDir:     `C:\Users\alice`,
		DownloadDir: `C:\Users\alice\Downloads`,
		Roots: []filetransfer.FSRoot{
			{ID: "desktop", Label: "Desktop", Path: `C:\Users\alice\Desktop`, Kind: "special"},
			{ID: "drive:C", Label: "C:", Path: `C:\`, Kind: "drive"},
		},
	})
	cs.handleFSMessage(helloRaw)

	entries := make([]filetransfer.FSEntry, 0, 12)
	for i := 0; i < 12; i++ {
		entries = append(entries, filetransfer.FSEntry{
			Name:    "file-" + string(rune('a'+i)) + ".bin",
			Path:    `C:\Users\alice\Desktop\file-` + string(rune('a'+i)) + `.bin`,
			Size:    int64(1024 * (i + 1)),
			ModTime: time.Now().Unix(),
		})
	}
	chunks, err := filetransfer.EncodeFSListResponses(filetransfer.FSMessage{
		RequestID: "req-1",
		OK:        true,
		Path:      `C:\Users\alice\Desktop`,
		Parent:    `C:\Users\alice`,
	}, entries)
	if err != nil {
		t.Fatalf("EncodeFSListResponses: %v", err)
	}
	for _, raw := range chunks {
		cs.handleFSMessage(raw)
	}
	snap = cs.fileManagerSnapshot()
	if !snap.FSSupported || !snap.Ready {
		t.Fatalf("expected remote FS ready, got %+v", snap)
	}
	if snap.Remote.Title != "WIN-HOST" || len(snap.Remote.Entries) != 12 {
		t.Fatalf("remote pane mismatch: title=%q count=%d", snap.Remote.Title, len(snap.Remote.Entries))
	}

	// Security: controller MUST fail closed on unapproved TransferID (never fall back to default dir or remote DestDir).
	if got, err := cs.resolveControllerDownloadDir(filetransfer.Manifest{TransferID: "forged", DestDir: "/etc"}); err == nil || got != "" {
		t.Fatalf("expected error for forged transferID, got (%q, %v)", got, err)
	}
	fm.mu.Lock()
	fm.approvedDownloadDirs["dl-ok"] = localDir
	fm.mu.Unlock()
	if got, err := cs.resolveControllerDownloadDir(filetransfer.Manifest{TransferID: "dl-ok", DestDir: "/etc"}); err != nil || got != localDir {
		t.Fatalf("expected approved localDir %q, got (%q, %v)", localDir, got, err)
	}
}

func TestDualPaneFileManagerUIModalsAndModesClassicAndN4(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	a, drain := makeTestAppWithUpdateQueue(t, appearanceDark)
	localDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(localDir, "notes.md"), []byte("# hi"), 0o644)

	cs := &controllerSession{
		app:                    a,
		targetName:             "SM-X800",
		term:                   newSessionTerminalStateForKind(protocol.SessionKindFiles, ""),
		heldKeys:               make(map[heldKey]bool),
		suppressedShortcutKeys: make(map[uint32]bool),
		done:                   make(chan struct{}),
	}
	cs.mediaConnected.Store(true)
	cs.enableFilesMode()
	fm := cs.ensureFileManager()
	cs.navigateFilePane("local", localDir)
	waitForFileTestCond(t, 2*time.Second, func() bool {
		snap := cs.fileManagerSnapshot()
		return !snap.Local.Loading && snap.Local.CurrentPath == localDir
	}, "local pane load")
	fm.fsSupported.Store(true)
	fm.ready.Store(true)
	fm.mu.Lock()
	fm.remote.deviceName = "SM-X800"
	fm.remote.platform = "android"
	fm.remote.currentPath = "/storage/emulated/0/Download"
	fm.remote.entries = []filetransfer.FSEntry{
		{Name: "clip.mp4", Path: "/storage/emulated/0/Download/clip.mp4", Size: 5_400_000, ModTime: time.Now().Unix()},
	}
	fm.mu.Unlock()
	a.session = cs

	// 1. N4 Standalone File Transfer window renders both panes + bottom transfer queue
	a.accountPrefs.ThemePreset = PresetIDN4
	ttN4 := ui.NewTester(func(c *ui.Context) {
		drain()
		a.sessionView(c)
	}, 1280, 780)
	for _, want := range []string{"Local", "SM-X800", "notes.md", "clip.mp4", "Transfer queue", "No tasks", "Upload", "Download"} {
		if !ttN4.HasText(want) {
			t.Fatalf("N4 standalone dual-pane missing %q; texts=%v", want, ttN4.Texts())
		}
	}

	// Expand queue & open New folder modal
	if err := ttN4.Click("Expand"); err != nil {
		t.Fatalf("click Expand queue: %v", err)
	}
	ttN4.Frame()
	if !ttN4.HasText("Collapse") {
		t.Fatalf("expected Collapse button after expanding queue; texts=%v", ttN4.Texts())
	}
	cs.openFileManagerModal("mkdir", "local")
	ttN4.Frame()
	if !ttN4.HasText("New folder") || !ttN4.HasText("Create") {
		t.Fatalf("N4 mkdir modal missing expected text; texts=%v", ttN4.Texts())
	}
	cs.closeFileManagerModal()

	// 2. N4 In-session desktop mode toggles dual-pane overlay with Back to desktop
	cs.term = newSessionTerminalStateForKind(protocol.SessionKindDesktop, "")
	cs.firstFrameReady.Store(true)
	fm.standalone.Store(false)
	fm.open.Store(false)
	cs.toggleFileManager()
	ttInSess := ui.NewTester(func(c *ui.Context) {
		drain()
		a.sessionView(c)
	}, 1280, 780)
	if !ttInSess.HasText("Dual-Pane File Transfer") || !ttInSess.HasText("Back to desktop") {
		t.Fatalf("N4 in-session file overlay missing header/back button; texts=%v", ttInSess.Texts())
	}

	// 3. Classic 12T Dual-Pane File Transfer rendering
	a.accountPrefs.ThemePreset = "12t"
	cs.term = newSessionTerminalStateForKind(protocol.SessionKindFiles, "")
	fm.standalone.Store(true)
	fm.open.Store(true)
	ttClassic := ui.NewTester(func(c *ui.Context) {
		drain()
		a.sessionView(c)
	}, 1280, 780)
	for _, want := range []string{"Local", "SM-X800", "notes.md", "clip.mp4", "Transfer queue", "Upload →", "← Download"} {
		if !ttClassic.HasText(want) {
			t.Fatalf("Classic dual-pane missing %q; texts=%v", want, ttClassic.Texts())
		}
	}
}

func TestHostApprovalIsolationForFileTransferClassicAndN4(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	cmdPath := filepath.Join(t.TempDir(), "host-approval-command.json")
	t.Setenv("DESKPEER_HOST_APPROVAL_COMMAND_PATH", cmdPath)

	a, drain := makeTestAppWithUpdateQueue(t, appearanceLight)
	a.applyHostApproval(hostsession.ApprovalState{
		SessionID:      "sess-files-1",
		ControllerID:   "ctrl-1",
		ControllerName: "MacBook Pro",
		SessionKind:    protocol.SessionKindFiles,
		Permissions:    protocol.FilesOnlyPermissions(),
		RequestedAt:    time.Now().Unix(),
		ExpiresAt:      time.Now().Add(time.Minute).Unix(),
	}, true)

	// 1. N4 Approval Modal shows dedicated File Transfer scope & hides desktop controls
	a.accountPrefs.ThemePreset = PresetIDN4
	ttN4 := ui.NewTester(func(c *ui.Context) {
		drain()
		a.view(c)
	}, 1280, 820)
	for _, want := range []string{"Remote File Transfer request", "Allow this device to transfer files?", "Allow File Transfer"} {
		if !ttN4.HasText(want) {
			t.Fatalf("N4 files approval modal missing %q; texts=%v", want, ttN4.Texts())
		}
	}
	for _, forbidden := range []string{"View only", "Mouse & keyboard", "Trust this device for future sessions"} {
		if ttN4.HasText(forbidden) {
			t.Fatalf("N4 files approval modal must NOT display desktop control %q", forbidden)
		}
	}

	// 2. Classic 12T Approval Modal shows dedicated File Transfer scope & writes FilesOnlyPermissions
	a.accountPrefs.ThemePreset = "12t"
	ttClassic := ui.NewTester(func(c *ui.Context) {
		drain()
		a.view(c)
	}, 1280, 820)
	if !ttClassic.HasText("Allow File Transfer") {
		t.Fatalf("Classic files approval modal missing Allow File Transfer; texts=%v", ttClassic.Texts())
	}
	if ttClassic.HasText("Allow View Only") || ttClassic.HasText("Mouse control") {
		t.Fatal("Classic files approval modal must NOT display desktop controls")
	}
	if err := ttClassic.Click("Allow File Transfer"); err != nil {
		t.Fatalf("click Allow File Transfer: %v", err)
	}
	ttClassic.Frame()

	cmd, err := hostsession.LoadApprovalCommand(cmdPath)
	if err != nil {
		t.Fatalf("LoadApprovalCommand: %v", err)
	}
	if cmd.Action != hostsession.ActionAllow || cmd.TrustController {
		t.Fatalf("unexpected approval command: %+v", cmd)
	}
	if cmd.Permissions != protocol.FilesOnlyPermissions() {
		t.Fatalf("permissions = %+v, want FilesOnlyPermissions", cmd.Permissions)
	}
	if strings.Contains(cmd.SessionID, " ") || cmd.SessionID != "sess-files-1" {
		t.Fatalf("sessionID = %q", cmd.SessionID)
	}

	// 3. Active host session banner & floating overlay hide desktop controls for SessionKindFiles
	a.applyHostApproval(hostsession.ApprovalState{}, false)
	a.showHostOverlayFn = func() {}
	a.destroyHostOverlayFn = func() {}
	a.applyHostSessionState(hostsession.State{
		Active:         true,
		SessionID:      "sess-files-1",
		ControllerID:   "ctrl-1",
		ControllerName: "MacBook Pro",
		SessionKind:    protocol.SessionKindFiles,
		Permissions:    protocol.FilesOnlyPermissions(),
		StartedAt:      time.Now().Unix(),
		UpdatedAt:      time.Now().Unix(),
	}, true)

	a.accountPrefs.ThemePreset = PresetIDN4
	ttN4Banner := ui.NewTester(a.view, 1200, 760)
	if !ttN4Banner.HasText("Remote File Transfer active") || !ttN4Banner.HasText("Kill Switch") {
		t.Fatalf("N4 active files host banner missing status/disconnect; texts=%v", ttN4Banner.Texts())
	}
	if ttN4Banner.HasText("Pause input") {
		t.Fatal("N4 active files host banner must hide Pause input")
	}
	ttN4Overlay := ui.NewTester(a.renderN4HostOverlay, 660, 82)
	if !ttN4Overlay.HasText("Remote File Transfer active") || !ttN4Overlay.HasText("Kill Switch") {
		t.Fatalf("N4 active files overlay missing status/disconnect; texts=%v", ttN4Overlay.Texts())
	}
	a.accountPrefs.ThemePreset = "12t"
	a.hostOverlayExpanded = true
	ttClassicDock := ui.NewTester(a.hostSessionOverlayView, hostSessionPanelWidth, hostSessionPanelCompactHeight)
	if !ttClassicDock.HasText("Remote File Transfer active") || !ttClassicDock.HasText("Kill Switch") {
		t.Fatalf("Classic active files dock missing status/disconnect; texts=%v", ttClassicDock.Texts())
	}
	if ttClassicDock.HasText("Pause Remote Input") || ttClassicDock.HasText("Expand Shield") {
		t.Fatal("Classic active files dock must hide desktop input/shield controls")
	}
}

func TestFileManagerCR3SecurityLifecycleAndUXRegression(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	localDir := t.TempDir()
	cs := &controllerSession{
		id:          "sess-fm-cr3",
		permissions: protocol.Permissions{Screen: true, Files: true}, // View-only + Files allowed
		filesReady:  true,
		done:        make(chan struct{}),
	}
	fm := cs.ensureFileManager()

	// 1. resolveControllerDownloadDir MUST fail closed for unknown/unapproved TransferID.
	if _, err := cs.resolveControllerDownloadDir(filetransfer.Manifest{TransferID: "unapproved-id"}); err == nil {
		t.Fatal("resolveControllerDownloadDir must reject unapproved TransferID (fail closed)")
	}

	// 2. Multi-file download completes ONLY after BOTH ackReceived AND filesDone >= fileCount, then evicts approvedDownloadDirs.
	taskID := "dl-race-1"
	fm.mu.Lock()
	fm.tasksByID[taskID] = &fileTransferTask{
		id:        taskID,
		direction: "download",
		name:      "folder",
		targetDir: localDir,
		localPath: localDir,
		status:    "active",
		cancelCh:  make(chan struct{}),
	}
	fm.tasks = append(fm.tasks, fm.tasksByID[taskID])
	fm.approvedDownloadDirs[taskID] = localDir
	fm.mu.Unlock()

	if dir, err := cs.resolveControllerDownloadDir(filetransfer.Manifest{TransferID: taskID}); err != nil || dir != localDir {
		t.Fatalf("approved download dir = (%q, %v), want (%q, nil)", dir, err, localDir)
	}
	// File 1 arrives before DownloadAck -> must NOT prematurely finish!
	cs.updateDownloadTaskFromEvent(filetransfer.Event{
		Type:     "complete",
		Manifest: filetransfer.Manifest{ID: "f1", TransferID: taskID},
		Total:    100,
	})
	fm.mu.Lock()
	if fm.tasksByID[taskID].status != "active" {
		t.Fatalf("download finalized before ackReceived: status=%q", fm.tasksByID[taskID].status)
	}
	fm.mu.Unlock()

	// DownloadAck arrives with FileCount=2 -> still active until File 2 finishes!
	cs.handleFSDownloadAck(filetransfer.FSMessage{
		Type:       filetransfer.FSMsgDownloadAck,
		TransferID: taskID,
		OK:         true,
		FileCount:  2,
		TotalBytes: 250,
	})
	fm.mu.Lock()
	if fm.tasksByID[taskID].status != "active" {
		t.Fatalf("download finalized at 1/2 files: status=%q", fm.tasksByID[taskID].status)
	}
	fm.mu.Unlock()

	// File 2 arrives -> now completes AND evicts approvedDownloadDirs!
	cs.updateDownloadTaskFromEvent(filetransfer.Event{
		Type:     "complete",
		Manifest: filetransfer.Manifest{ID: "f2", TransferID: taskID},
		Total:    150,
	})
	fm.mu.Lock()
	doneStatus := fm.tasksByID[taskID].status
	fm.mu.Unlock()
	if doneStatus != "done" {
		t.Fatalf("download status after 2/2 = %q, want done", doneStatus)
	}
	if _, err := cs.resolveControllerDownloadDir(filetransfer.Manifest{TransferID: taskID}); err == nil {
		t.Fatal("approvedDownloadDirs must be evicted immediately after download completion")
	}

	// 3. Filter prunes hidden selections & SelectedCount reflects visible entries only.
	fm.mu.Lock()
	fm.local.entries = []filetransfer.FSEntry{
		{Name: "alpha.txt", Path: filepath.Join(localDir, "alpha.txt")},
		{Name: "beta.txt", Path: filepath.Join(localDir, "beta.txt")},
	}
	fm.local.selected = map[string]bool{
		filepath.Join(localDir, "alpha.txt"): true,
		filepath.Join(localDir, "beta.txt"):  true,
	}
	fm.mu.Unlock()
	cs.setFilePaneFilter("local", "alpha")
	snap := cs.fileManagerSnapshot()
	if snap.Local.SelectedCount != 1 {
		t.Fatalf("SelectedCount after filter = %d, want 1", snap.Local.SelectedCount)
	}
	fm.mu.Lock()
	sel := selectedEntriesInOrder(&fm.local)
	fm.mu.Unlock()
	if len(sel) != 1 || sel[0].Name != "alpha.txt" {
		t.Fatalf("selectedEntriesInOrder after filter = %+v, want only alpha.txt", sel)
	}

	// 4. closeFileManagerModal is ignored while modal.busy == true.
	fm.mu.Lock()
	fm.modal = fileManagerModal{kind: "mkdir", side: "remote", busy: true}
	fm.mu.Unlock()
	cs.closeFileManagerModal()
	fm.mu.Lock()
	if fm.modal.kind != "mkdir" || !fm.modal.busy {
		t.Fatalf("closeFileManagerModal must not dismiss busy modal: %+v", fm.modal)
	}
	fm.modal = fileManagerModal{}
	fm.mu.Unlock()

	// 5. FSMsgHello{OK: false} sets fm.ready=true so standalone Waiting Overlay clears to show error banner.
	fm.standalone.Store(true)
	fm.ready.Store(false)
	rawHelloErr, _ := filetransfer.EncodeFSMessage(filetransfer.FSMessage{
		Type:  filetransfer.FSMsgHello,
		OK:    false,
		Error: "File transfer is disabled on the remote device.",
	})
	cs.handleFSMessage(rawHelloErr)
	if !fm.ready.Load() {
		t.Fatal("FSMsgHello error must set fm.ready=true so standalone Files session reveals the error banner")
	}

	// 6. canCaptureWinKey is blocked when file manager is open.
	fm.standalone.Store(false)
	fm.open.Store(true)
	cs.sessionWinFocused.Store(true)
	cs.permissions = protocol.AllPermissions()
	if cs.canCaptureWinKey() {
		t.Fatal("canCaptureWinKey must be false while dual-pane file manager overlay is open")
	}

	// 7. Live permission revocation cancels active tasks & closes non-standalone file manager.
	fm.mu.Lock()
	fm.tasksByID["dl-revoke"] = &fileTransferTask{id: "dl-revoke", direction: "download", status: "active", cancelCh: make(chan struct{})}
	fm.tasks = append(fm.tasks, fm.tasksByID["dl-revoke"])
	fm.approvedDownloadDirs["dl-revoke"] = localDir
	fm.mu.Unlock()
	cs.setPermissions(protocol.Permissions{Screen: true, Files: false})
	if fm.open.Load() {
		t.Fatal("revoking Files permission must close non-standalone file manager overlay")
	}
	if _, err := cs.resolveControllerDownloadDir(filetransfer.Manifest{TransferID: "dl-revoke"}); err == nil {
		t.Fatal("revoking Files permission must clear approvedDownloadDirs")
	}

	// 8. N4 View-Only session with Files=true keeps FilesDisabled=false (toolbar button enabled).
	a, _ := makeTestAppWithUpdateQueue(t, appearanceLight)
	csVO := &controllerSession{
		id:          "sess-vo-files",
		permissions: protocol.Permissions{Screen: true, Files: true},
		filesReady:  true,
		done:        make(chan struct{}),
	}
	csVO.channels.Files = &webrtc.DataChannel{}
	stVO := a.buildN4SessionState(&ui.Context{}, csVO, sessionStageStatus{})
	if !stVO.ViewOnly || stVO.FilesDisabled {
		t.Fatalf("View-Only with Files=true: ViewOnly=%v FilesDisabled=%v, want (true, false)", stVO.ViewOnly, stVO.FilesDisabled)
	}
}

func TestSessionWindowFollowsLightAndDarkThemeAndRendersFileTransfer(t *testing.T) {
	setupSettingsTestLocale(t, "zh-Hans")
	isolateThemeHooksForTest(t)

	outDir := os.Getenv("DESKPEER_UI_PREVIEW_DIR")
	savePreview := func(name string, view func(*ui.Context)) {
		img := ui.Render(view, 1280, 800, 2)
		if img == nil {
			t.Fatalf("render %s returned nil image", name)
		}
		if outDir == "" {
			return
		}
		_ = os.MkdirAll(outDir, 0o755)
		f, err := os.Create(filepath.Join(outDir, name+".png"))
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatalf("encode %s: %v", name, err)
		}
	}

	buildSampleSession := func(appearance int, preset string, desktopMode bool) (*app, func()) {
		a, drain := makeTestAppWithUpdateQueue(t, appearance)
		a.accountPrefs.ThemePreset = preset
		cs := &controllerSession{
			id:              "sess-ft-preview",
			app:             a,
			targetID:        "dev-win-1",
			targetName:      "DESKTOP-P68O8P6",
			targetPlatform:  "windows",
			permissions:     protocol.AllPermissions(),
			filesReady:      true,
			telemetry:       session.TelemetrySnapshot{RTTMs: 57},
			done:            make(chan struct{}),
			selectedMonitor: 0,
			monitors:        []protocol.MonitorInfo{{ID: 0, Width: 2560, Height: 1440, RefreshRate: 120, Primary: true}},
			resolutionPresets: []protocol.ResolutionPreset{
				{Name: "Native", Width: 2560, Height: 1440},
			},
			videoFPSIndex: 1,
		}
		cs.mediaConnected.Store(true)
		if desktopMode {
			cs.term = newSessionTerminalStateForKind(protocol.SessionKindDesktop, "")
			cs.firstFrameReady.Store(true)
			cs.bitmap = ui.NewBitmap(sampleDesktopPreview())
		} else {
			cs.enableFilesMode()
			fm := cs.ensureFileManager()
			fm.fsSupported.Store(true)
			fm.ready.Store(true)
			now := time.Now().Unix()
			fm.mu.Lock()
			fm.local.currentPath = "/Users/yangguofeng/Desktop"
			fm.local.parentPath = "/Users/yangguofeng"
			fm.local.roots = []filetransfer.FSRoot{
				{ID: "all", Label: "All", Path: "", Kind: "all"},
				{ID: "desktop", Label: "Desktop", Path: "/Users/yangguofeng/Desktop", Kind: "quick"},
				{ID: "downloads", Label: "Downloads", Path: "/Users/yangguofeng/Downloads", Kind: "quick"},
				{ID: "documents", Label: "Documents", Path: "/Users/yangguofeng/Documents", Kind: "quick"},
				{ID: "pictures", Label: "Pictures", Path: "/Users/yangguofeng/Pictures", Kind: "quick"},
				{ID: "home", Label: "Home", Path: "/Users/yangguofeng", Kind: "quick"},
			}
			fm.local.entries = []filetransfer.FSEntry{
				{Name: "工作项目", Path: "/Users/yangguofeng/Desktop/工作项目", IsDir: true, ModTime: now},
				{Name: "设计稿归档", Path: "/Users/yangguofeng/Desktop/设计稿归档", IsDir: true, ModTime: now},
				{Name: "生产发布包", Path: "/Users/yangguofeng/Desktop/生产发布包", IsDir: true, ModTime: now},
				{Name: "release-v0.0.66.zip", Path: "/Users/yangguofeng/Desktop/release-v0.0.66.zip", Size: 124 * 1024 * 1024, ModTime: now},
				{Name: "产品方案.pdf", Path: "/Users/yangguofeng/Desktop/产品方案.pdf", Size: 18_400_000, ModTime: now - 3600},
				{Name: "nginx.conf", Path: "/Users/yangguofeng/Desktop/nginx.conf", Size: 4200, ModTime: now - 7200},
				{Name: "README.md", Path: "/Users/yangguofeng/Desktop/README.md", Size: 12_600, ModTime: now - 9000},
				{Name: "演示录屏.mp4", Path: "/Users/yangguofeng/Desktop/演示录屏.mp4", Size: 64_800_000, ModTime: now - 10800},
			}
			fm.local.selected["/Users/yangguofeng/Desktop/release-v0.0.66.zip"] = true
			fm.local.selected["/Users/yangguofeng/Desktop/产品方案.pdf"] = true

			fm.remote.deviceName = "DESKTOP-P68O8P6"
			fm.remote.platform = "windows"
			fm.remote.separator = `\`
			fm.remote.currentPath = `C:\Users\yangguofeng\Desktop`
			fm.remote.parentPath = `C:\Users\yangguofeng`
			fm.remote.roots = []filetransfer.FSRoot{
				{ID: "all", Label: "All", Path: "", Kind: "all"},
				{ID: "desktop", Label: "Desktop", Path: `C:\Users\yangguofeng\Desktop`, Kind: "quick"},
				{ID: "downloads", Label: "Downloads", Path: `C:\Users\yangguofeng\Downloads`, Kind: "quick"},
				{ID: "documents", Label: "Documents", Path: `C:\Users\yangguofeng\Documents`, Kind: "quick"},
				{ID: "c", Label: "Windows (C:)", Path: `C:\`, Kind: "drive"},
				{ID: "d", Label: "Data (D:)", Path: `D:\`, Kind: "drive"},
			}
			fm.remote.entries = []filetransfer.FSEntry{
				{Name: "工作资料", Path: `C:\Users\yangguofeng\Desktop\工作资料`, IsDir: true, ModTime: now},
				{Name: "客户端构建", Path: `C:\Users\yangguofeng\Desktop\客户端构建`, IsDir: true, ModTime: now},
				{Name: "架构文档.md", Path: `C:\Users\yangguofeng\Desktop\架构文档.md`, Size: 48_500, ModTime: now},
				{Name: "会议纪要.pdf", Path: `C:\Users\yangguofeng\Desktop\会议纪要.pdf`, Size: 14_800_000, ModTime: now - 3600},
				{Name: "DeskPeer.exe", Path: `C:\Users\yangguofeng\Desktop\DeskPeer.exe`, Size: 22_100_000, ModTime: now - 7200},
				{Name: "部署脚本.sh", Path: `C:\Users\yangguofeng\Desktop\部署脚本.sh`, Size: 6300, ModTime: now - 9000},
				{Name: "日志汇总.zip", Path: `C:\Users\yangguofeng\Desktop\日志汇总.zip`, Size: 8_500_000, ModTime: now - 10800},
				{Name: "屏幕截图.png", Path: `C:\Users\yangguofeng\Desktop\屏幕截图.png`, Size: 2_400_000, ModTime: now - 12000},
			}
			fm.remote.selected[`C:\Users\yangguofeng\Desktop\会议纪要.pdf`] = true
			fm.remote.selected[`C:\Users\yangguofeng\Desktop\日志汇总.zip`] = true
			fm.queueExpanded = true
			t1 := &fileTransferTask{
				id: "t-up-1", direction: "upload", name: "release-v0.0.66.zip",
				status: "active", totalBytes: 124 * 1024 * 1024, sentBytes: 84 * 1024 * 1024,
			}
			t2 := &fileTransferTask{
				id: "t-dl-1", direction: "download", name: "会议纪要.pdf",
				status: "done", totalBytes: 14_800_000, sentBytes: 14_800_000,
				localPath: "/Users/yangguofeng/Desktop/会议纪要.pdf",
			}
			fm.tasks = []*fileTransferTask{t1, t2}
			fm.tasksByID[t1.id] = t1
			fm.tasksByID[t2.id] = t2
			fm.mu.Unlock()
		}
		a.sessions = []*controllerSession{cs}
		a.session = cs
		return a, drain
	}

	// 1. 12T Light File Transfer must render a light canvas & top bar (regression for forced darkPalette).
	appLight12T, drain1 := buildSampleSession(appearanceLight, "12t", false)
	imgLight := ui.Render(func(c *ui.Context) { drain1(); appLight12T.sessionView(c) }, 1280, 800, 1)
	topPx := imgLight.RGBAAt(640, 16)
	canvasPx := imgLight.RGBAAt(640, 260)
	if topPx.R < 220 || topPx.G < 215 || topPx.B < 225 {
		t.Fatalf("12T Light file transfer top bar expected light background, got rgba(%d,%d,%d,%d)", topPx.R, topPx.G, topPx.B, topPx.A)
	}
	if canvasPx.R < 220 || canvasPx.G < 215 || canvasPx.B < 225 {
		t.Fatalf("12T Light file transfer canvas expected light background, got rgba(%d,%d,%d,%d)", canvasPx.R, canvasPx.G, canvasPx.B, canvasPx.A)
	}
	savePreview("files_12t_light", func(c *ui.Context) { drain1(); appLight12T.sessionView(c) })

	// 2. 12T Dark File Transfer must render a dark canvas & top bar.
	appDark12T, drain2 := buildSampleSession(appearanceDark, "12t", false)
	imgDark := ui.Render(func(c *ui.Context) { drain2(); appDark12T.sessionView(c) }, 1280, 800, 1)
	darkTopPx := imgDark.RGBAAt(640, 16)
	if darkTopPx.R > 45 || darkTopPx.G > 45 || darkTopPx.B > 55 {
		t.Fatalf("12T Dark file transfer top bar expected dark background, got rgba(%d,%d,%d,%d)", darkTopPx.R, darkTopPx.G, darkTopPx.B, darkTopPx.A)
	}
	savePreview("files_12t_dark", func(c *ui.Context) { drain2(); appDark12T.sessionView(c) })

	// 3. 12T Light Remote Desktop keeps light top chrome while preserving dark video letterbox backdrop.
	appDesktopLight, drain3 := buildSampleSession(appearanceLight, "12t", true)
	imgDesktopLight := ui.Render(func(c *ui.Context) { drain3(); appDesktopLight.sessionView(c) }, 1280, 900, 1)
	savePreview("session_desktop_12t_light", func(c *ui.Context) { drain3(); appDesktopLight.sessionView(c) })
	dtTopPx := imgDesktopLight.RGBAAt(640, 16)
	dtStagePx := imgDesktopLight.RGBAAt(640, 890)
	if dtTopPx.R < 220 || dtTopPx.G < 215 || dtTopPx.B < 225 {
		t.Fatalf("12T Light desktop session chrome expected light top bar, got rgba(%d,%d,%d,%d)", dtTopPx.R, dtTopPx.G, dtTopPx.B, dtTopPx.A)
	}
	if dtStagePx.R > 40 || dtStagePx.G > 40 || dtStagePx.B > 50 {
		t.Fatalf("12T Light desktop video letterbox expected dark stage backdrop, got rgba(%d,%d,%d,%d)", dtStagePx.R, dtStagePx.G, dtStagePx.B, dtStagePx.A)
	}

	// 4. N4 Light File Transfer preview.
	appLightN4, drain4 := buildSampleSession(appearanceLight, PresetIDN4, false)
	savePreview("files_n4_light", func(c *ui.Context) { drain4(); appLightN4.sessionView(c) })
}
