package main

import (
	"image"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/clipboard"
	"syngnat.top/deskpeer/internal/filetransfer"
	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/input"
	"syngnat.top/deskpeer/internal/protocol"
)

func localPasteKeyEvent() ui.InputEvent {
	if runtime.GOOS == "darwin" {
		return ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyV, PhysicalKey: ui.KeyV, Code: ui.CodeKeyV, Mods: ui.Super}
	}
	return ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyV, PhysicalKey: ui.KeyV, Code: ui.CodeKeyV, Mods: ui.Ctrl}
}

func localCopyKeyEvent() ui.InputEvent {
	if runtime.GOOS == "darwin" {
		return ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyC, PhysicalKey: ui.KeyC, Code: ui.CodeKeyC, Mods: ui.Super}
	}
	return ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyC, PhysicalKey: ui.KeyC, Code: ui.CodeKeyC, Mods: ui.Ctrl}
}

func TestControllerLocalFilePastePrepareStreamAndReplayChord(t *testing.T) {
	srcRoot := t.TempDir()
	docPath := filepath.Join(srcRoot, "spec.txt")
	if err := os.WriteFile(docPath, []byte("spec-body"), 0o600); err != nil {
		t.Fatal(err)
	}
	folderPath := filepath.Join(srcRoot, "bundle")
	if err := os.MkdirAll(folderPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folderPath, "child.txt"), []byte("child-body"), 0o600); err != nil {
		t.Fatal(err)
	}
	encoded, err := clipboard.EncodeFiles([]string{docPath, folderPath})
	if err != nil {
		t.Fatal(err)
	}

	backend := &fakeClipboardBackend{}
	backend.set(clipboard.KindFiles, encoded)

	cs, _, ctrlMsgs, ctrlMu := newTestClipboardSession(t, backend)
	cs.targetPlatform = "windows"
	cs.sessionWinFocused.Store(true)
	cs.app.session = cs

	var inputMu sync.Mutex
	var sentInputs []input.Event
	cs.inputSender = func(ev input.Event) {
		inputMu.Lock()
		sentInputs = append(sentInputs, ev)
		inputMu.Unlock()
	}

	hostRxBase := t.TempDir()
	hostRx, err := filetransfer.NewReceiver(hostRxBase)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hostRx.Close() }()
	var hostCollector filetransfer.ClipboardPasteBatch
	var hostReadyPaths []string
	var hostMu sync.Mutex
	readyDone := make(chan struct{}, 1)

	cs.clipPaste.filesSendFn = func(frame []byte) error {
		hostMu.Lock()
		defer hostMu.Unlock()
		ev, herr := hostRx.Handle(frame)
		if herr != nil {
			t.Errorf("hostRx.Handle: %v", herr)
			return herr
		}
		if ev.Type == "complete" {
			stageDir := hostRx.ClipboardPasteStageDir(ev.Manifest.BatchID)
			if paths, ok := hostCollector.Add(ev, stageDir); ok {
				hostReadyPaths = paths
				en := true
				go cs.handleControlClipboardFilesReady(protocol.ControlMessage{
					Type:             protocol.ControlClipboardFilesReady,
					ClipboardBatchID: ev.Manifest.BatchID,
					Enabled:          &en,
				})
				select {
				case readyDone <- struct{}{}:
				default:
				}
			}
		}
		return nil
	}

	// Trigger paste shortcut -> must intercept (return true) and emit ControlClipboardFilesPrepare.
	if !cs.tryHandleClipboardFileKey(localPasteKeyEvent()) {
		t.Fatal("expected paste shortcut with local KindFiles to be intercepted")
	}

	var batchID string
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		ctrlMu.Lock()
		for _, m := range *ctrlMsgs {
			if m.Type == protocol.ControlClipboardFilesPrepare {
				batchID = m.ClipboardBatchID
				break
			}
		}
		ctrlMu.Unlock()
		if batchID != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if batchID == "" {
		t.Fatal("expected ControlClipboardFilesPrepare to be sent")
	}

	// Host authorizes batch and replies Accept.
	stageDir, err := filetransfer.ClipboardStagingDir(hostRxBase, batchID)
	if err != nil {
		t.Fatal(err)
	}
	if err := hostRx.AuthorizeClipboardPasteBatch(batchID, stageDir); err != nil {
		t.Fatal(err)
	}
	okTrue := true
	cs.handleControlClipboardFilesAccept(protocol.ControlMessage{
		Type:             protocol.ControlClipboardFilesAccept,
		ClipboardBatchID: batchID,
		Enabled:          &okTrue,
	})

	select {
	case <-readyDone:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for host paste batch completion")
	}

	// Wait for controller to synthesize remote Ctrl+V chord after Ready.
	deadline = time.Now().Add(2 * time.Second)
	replayedPaste := false
	for time.Now().Before(deadline) {
		inputMu.Lock()
		for _, ev := range sentInputs {
			if ev.Type == "key" && ev.Action == "down" && ev.Code == uint32(ui.CodeKeyV) {
				replayedPaste = true
				break
			}
		}
		inputMu.Unlock()
		if replayedPaste {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !replayedPaste {
		t.Fatalf("expected controller to synthesize remote Ctrl+V after Ready, sentInputs=%+v", sentInputs)
	}
	hostMu.Lock()
	if len(hostReadyPaths) != 2 || filepath.Base(hostReadyPaths[0]) != "spec.txt" || filepath.Base(hostReadyPaths[1]) != "bundle" {
		t.Fatalf("unexpected hostReadyPaths=%#v", hostReadyPaths)
	}
	hostMu.Unlock()

	// Pressing paste a second time with unchanged local clipboard must pass through without re-uploading.
	if cs.tryHandleClipboardFileKey(localPasteKeyEvent()) {
		t.Fatal("expected second paste with already-synced hash to pass straight through")
	}
}

func TestControllerLocalFilePasteSkipsAutoReplayAfterRemoteInteraction(t *testing.T) {
	src := filepath.Join(t.TempDir(), "slow.txt")
	if err := os.WriteFile(src, []byte("slow-data"), 0o600); err != nil {
		t.Fatal(err)
	}
	encoded, err := clipboard.EncodeFiles([]string{src})
	if err != nil {
		t.Fatal(err)
	}
	backend := &fakeClipboardBackend{}
	backend.set(clipboard.KindFiles, encoded)

	cs, _, ctrlMsgs, ctrlMu := newTestClipboardSession(t, backend)
	cs.targetPlatform = "windows"
	cs.sessionWinFocused.Store(true)
	cs.app.session = cs

	var inputMu sync.Mutex
	var sentInputs []input.Event
	cs.inputSender = func(ev input.Event) {
		inputMu.Lock()
		sentInputs = append(sentInputs, ev)
		inputMu.Unlock()
	}

	framesReceived := make(chan struct{}, 1)
	cs.clipPaste.filesSendFn = func(frame []byte) error {
		if len(frame) > 0 && frame[0] == 3 { // complete
			select {
			case framesReceived <- struct{}{}:
			default:
			}
		}
		return nil
	}

	if !cs.tryHandleClipboardFileKey(localPasteKeyEvent()) {
		t.Fatal("expected paste interception")
	}
	var batchID string
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		ctrlMu.Lock()
		for _, m := range *ctrlMsgs {
			if m.Type == protocol.ControlClipboardFilesPrepare {
				batchID = m.ClipboardBatchID
				break
			}
		}
		ctrlMu.Unlock()
		if batchID != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	okTrue := true
	cs.handleControlClipboardFilesAccept(protocol.ControlMessage{
		Type:             protocol.ControlClipboardFilesAccept,
		ClipboardBatchID: batchID,
		Enabled:          &okTrue,
	})
	select {
	case <-framesReceived:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for file frames")
	}

	// User clicks elsewhere on remote desktop before Ready arrives -> must NOT auto-inject Ctrl+V.
	cs.noteRemoteInteraction()
	cs.handleControlClipboardFilesReady(protocol.ControlMessage{
		Type:             protocol.ControlClipboardFilesReady,
		ClipboardBatchID: batchID,
		Enabled:          &okTrue,
	})
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		snap := cs.fileTransferSnapshot()
		if !snap.active && snap.tone == badgeSuccess {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if snap := cs.fileTransferSnapshot(); snap.active || snap.tone != badgeSuccess {
		t.Fatalf("expected completed success card, got %+v", snap)
	}

	inputMu.Lock()
	defer inputMu.Unlock()
	for _, ev := range sentInputs {
		if ev.Type == "key" && ev.Code == uint32(ui.CodeKeyV) {
			t.Fatalf("expected NO auto-replayed Ctrl+V after remote interaction, got %+v", sentInputs)
		}
	}
}

func TestControllerRemoteClipboardOfferAutoPullOnCopyIntentAndManualAction(t *testing.T) {
	t.Setenv("DESKPEER_DOWNLOAD_DIR", t.TempDir())
	backend := &fakeClipboardBackend{}
	cs, _, ctrlMsgs, ctrlMu := newTestClipboardSession(t, backend)
	cs.sessionWinFocused.Store(true)
	cs.app.session = cs

	// Case 1: Offer arrives WITHOUT recent copy intent -> must NOT auto-pull, must show manual action card.
	cs.handleControlClipboardFilesOffer(protocol.ControlMessage{
		Type:             protocol.ControlClipboardFilesOffer,
		ClipboardOfferID: "offer-manual",
		FileCount:        1,
		Total:            1024,
		ClipboardFiles:   []protocol.ClipboardFileMeta{{Name: "remote.zip", Size: 1024}},
	})
	ctrlMu.Lock()
	if len(*ctrlMsgs) != 0 {
		ctrlMu.Unlock()
		t.Fatalf("expected zero auto-pulls without copy intent, got %+v", *ctrlMsgs)
	}
	ctrlMu.Unlock()
	snap := cs.fileTransferSnapshot()
	if !snap.visible || !snap.hasAction {
		t.Fatalf("expected visible action card for manual pull, got %+v", snap)
	}

	// Clicking card action triggers ControlClipboardFilesPull.
	cs.triggerFileTransferCardAction()
	ctrlMu.Lock()
	if len(*ctrlMsgs) != 1 || (*ctrlMsgs)[0].Type != protocol.ControlClipboardFilesPull || (*ctrlMsgs)[0].ClipboardOfferID != "offer-manual" {
		ctrlMu.Unlock()
		t.Fatalf("expected manual ControlClipboardFilesPull, got %+v", *ctrlMsgs)
	}
	ctrlMu.Unlock()

	// Case 2: User presses Cmd+C / Ctrl+C inside remote desktop -> small offer auto-pulls and writes local clipboard.
	cs.tryHandleClipboardFileKey(localCopyKeyEvent())
	src := filepath.Join(t.TempDir(), "invoice.pdf")
	if err := os.WriteFile(src, []byte("pdf-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	cs.handleControlClipboardFilesOffer(protocol.ControlMessage{
		Type:             protocol.ControlClipboardFilesOffer,
		ClipboardOfferID: "offer-auto",
		FileCount:        1,
		Total:            int64(len("pdf-bytes")),
		ClipboardFiles:   []protocol.ClipboardFileMeta{{Name: "invoice.pdf", Size: int64(len("pdf-bytes"))}},
	})
	ctrlMu.Lock()
	var pullBatchID string
	for _, m := range *ctrlMsgs {
		if m.Type == protocol.ControlClipboardFilesPull && m.ClipboardOfferID == "offer-auto" {
			pullBatchID = m.ClipboardBatchID
		}
	}
	ctrlMu.Unlock()
	if pullBatchID == "" {
		t.Fatalf("expected auto-pull ControlClipboardFilesPull after copy intent, got %+v", *ctrlMsgs)
	}

	// Stream the authorized PurposeClipboardPaste frames back to controller.
	var frames [][]byte
	if err := filetransfer.SendClipboardPasteBatchWithOpener(nil, pullBatchID, []string{src}, nil, func(b []byte) error {
		frames = append(frames, append([]byte(nil), b...))
		return nil
	}, nil, nil); err != nil {
		t.Fatal(err)
	}
	for _, f := range frames {
		cs.handleFile(f)
	}

	_, _, writes := backend.stats()
	if len(writes) != 1 || writes[0].kind != clipboard.KindFiles {
		t.Fatalf("expected 1 local KindFiles clipboard write, got %+v", writes)
	}
	paths, err := clipboard.DecodeFiles(writes[0].data)
	if err != nil || len(paths) != 1 || filepath.Base(paths[0]) != "invoice.pdf" {
		t.Fatalf("unexpected local clipboard paths = %#v, err=%v", paths, err)
	}
}

func TestVideoStageFileDragOverOccludesNativePresenterAndSanitizesDropPaths(t *testing.T) {
	backend := &fakeClipboardBackend{}
	cs, _, _, _ := newTestClipboardSession(t, backend)
	cs.firstFrameReady.Store(true)
	cs.app.session = cs

	if isVideoStageOccluded(cs) {
		t.Fatal("expected clean active desktop session not to be occluded")
	}
	cs.setFileDragOver(true)
	if !isVideoStageOccluded(cs) {
		t.Fatal("fileDragOver=true must occlude Route B native presenter so drop overlay stays visible")
	}
	cs.setFileDragOver(false)
	if isVideoStageOccluded(cs) {
		t.Fatal("clearing fileDragOver must restore direct presentation eligibility")
	}

	root := t.TempDir()
	reg := filepath.Join(root, "photo.png")
	if err := os.WriteFile(reg, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "subdir")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link.png")
	_ = os.Symlink(reg, link)

	cleaned := sanitizeDroppedLocalPaths([]string{reg, reg, dir, link, filepath.Join(root, "missing.txt")})
	if len(cleaned) != 2 || cleaned[0] != reg || cleaned[1] != dir {
		t.Fatalf("sanitizeDroppedLocalPaths = %#v, want [%s %s]", cleaned, reg, dir)
	}
}

func TestHostOverlayDroppedFilesEnqueuesSendFileCommands(t *testing.T) {
	isolateThemeHooksForTest(t)
	cfgDir := t.TempDir()
	cmdPath := filepath.Join(cfgDir, "host-session-command.json")
	t.Setenv("DESKPEER_HOST_SESSION_COMMAND_PATH", cmdPath)

	a, _ := makeTestAppWithUpdateQueue(t, appearanceLight)
	a.hostSessionActive = true
	a.hostSession = hostsession.State{
		SessionID:   "host-sess-1",
		Permissions: protocol.AllPermissions(),
	}

	dropDir := t.TempDir()
	f1 := filepath.Join(dropDir, "a.txt")
	f2 := filepath.Join(dropDir, "b.txt")
	if err := os.WriteFile(f1, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("2"), 0o600); err != nil {
		t.Fatal(err)
	}
	sym := filepath.Join(dropDir, "sym.txt")
	_ = os.Symlink(f1, sym)

	a.handleHostOverlayDroppedFiles([]string{f1, f2, sym})

	queueDir := hostsession.CommandQueueDir(cmdPath)
	deadline := time.Now().Add(2 * time.Second)
	var cmds []hostsession.QueuedCommand
	for time.Now().Before(deadline) {
		var err error
		cmds, err = hostsession.LoadQueuedCommands(queueDir)
		if err == nil && len(cmds) == 2 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if len(cmds) != 2 {
		t.Fatalf("expected 2 queued send_file commands (symlink ignored), got %d: %+v", len(cmds), cmds)
	}
	for _, qc := range cmds {
		if qc.Command.Action != hostsession.ActionSendFile || qc.Command.SessionID != "host-sess-1" {
			t.Fatalf("unexpected queued command: %+v", qc.Command)
		}
	}
}

func TestVideoDropOverlayRendersInAllThemes(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	for _, preset := range []string{"12t", "n4", "minimal"} {
		t.Run(preset, func(t *testing.T) {
			a, drain := makeTestAppWithUpdateQueue(t, appearanceLight)
			a.accountPrefs.ThemePreset = preset
			cs := &controllerSession{
				app:         a,
				id:          "sess-drop-ui",
				permissions: protocol.AllPermissions(),
				bitmap:      ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 320, 180))),
				done:        make(chan struct{}),
			}
			cs.mediaConnected.Store(true)
			cs.firstFrameReady.Store(true)
			cs.filesReady = true
			cs.filesReadyAtomic.Store(true)
			a.session = cs

			droppedFile := filepath.Join(t.TempDir(), "dropped.txt")
			if err := os.WriteFile(droppedFile, []byte("drop-me"), 0o600); err != nil {
				t.Fatal(err)
			}

			tt := ui.NewTester(a.sessionView, 960, 600)
			tt.Frame()
			// Simulate real OS file drag-and-drop onto center of remote video stage.
			if !tt.DropFiles(480, 320, droppedFile) {
				t.Fatalf("%s: expected video stage to accept OS file drop", preset)
			}
			drain()
			tt.Frame()
			if cs.fileDragOver.Load() {
				t.Fatalf("%s: expected fileDragOver=false after drop completes", preset)
			}
			// Without an open WebRTC DataChannel, handleDroppedLocalPaths still accepts
			// the drop cleanly and notifies the user (no panic, no silent ignore).
			if snap := cs.fileTransferSnapshot(); !snap.visible && cs.sessionToastText == "" {
				t.Fatalf("%s: expected file transfer feedback or toast after drop", preset)
			}

			// Verify drop overlay prompt renders cleanly in 12T/Minimal.
			if preset != "n4" {
				p := a.resolvePalette(nil, false)
				ov := ui.NewTester(func(c *ui.Context) {
					renderLegacyVideoDropOverlay(c, p, true)
				}, 960, 600)
				ov.Frame()
				if !ov.HasText(tr("Drop files or folders to send to remote device")) {
					t.Fatalf("%s: expected drop overlay prompt text", preset)
				}
			}
		})
	}
}
