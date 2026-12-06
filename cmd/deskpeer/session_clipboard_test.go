package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/clipboard"
	"syngnat.top/deskpeer/internal/filetransfer"
	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
)

type fakeClipboardBackend struct {
	mu               sync.Mutex
	kind             clipboard.Kind
	data             []byte
	seq              uint64
	readCalls        int
	changeCountCalls int
	writes           []fakeClipboardWrite
}

type fakeClipboardWrite struct {
	kind clipboard.Kind
	data []byte
}

func (f *fakeClipboardBackend) set(kind clipboard.Kind, data []byte) {
	f.mu.Lock()
	f.kind = kind
	f.data = append([]byte(nil), data...)
	f.seq++
	f.mu.Unlock()
}

func (f *fakeClipboardBackend) Read() (clipboard.Kind, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readCalls++
	if len(f.data) == 0 {
		return 0, nil, nil
	}
	return f.kind, append([]byte(nil), f.data...), nil
}

func (f *fakeClipboardBackend) Write(kind clipboard.Kind, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.kind = kind
	f.data = append([]byte(nil), data...)
	f.seq++
	f.writes = append(f.writes, fakeClipboardWrite{kind: kind, data: append([]byte(nil), data...)})
	return nil
}

func (f *fakeClipboardBackend) ChangeCount() (uint64, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.changeCountCalls++
	return f.seq, true
}

func (f *fakeClipboardBackend) stats() (reads, changes int, writes []fakeClipboardWrite) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]fakeClipboardWrite, len(f.writes))
	copy(out, f.writes)
	return f.readCalls, f.changeCountCalls, out
}

func makeMinimalPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 12, G: 120, B: 220, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func newTestClipboardSession(t *testing.T, backend clipboard.Backend) (*controllerSession, chan []byte, *[]protocol.ControlMessage, *sync.Mutex) {
	t.Helper()
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)
	a, _ := makeTestAppWithUpdateQueue(t, appearanceLight)
	sentCh := make(chan []byte, 16)
	var ctrlMu sync.Mutex
	var ctrlMsgs []protocol.ControlMessage

	cs := &controllerSession{
		app:              a,
		id:               "sess-clip-test",
		permissions:      protocol.AllPermissions(),
		clipboardWakeCh:  make(chan struct{}, 1),
		clipboardBackend: backend,
		clipboardSendFn: func(frame []byte) error {
			cp := append([]byte(nil), frame...)
			sentCh <- cp
			return nil
		},
		controlSendFn: func(msg protocol.ControlMessage) error {
			ctrlMu.Lock()
			ctrlMsgs = append(ctrlMsgs, msg)
			ctrlMu.Unlock()
			return nil
		},
		done: make(chan struct{}),
	}
	cs.clipboardSyncEnabled.Store(true)
	t.Cleanup(func() {
		cs.closed.Store(true)
		cs.closeDone()
	})
	return cs, sentCh, &ctrlMsgs, &ctrlMu
}

func TestClipboardLoopNeverSendsKindFilesFocusedOrUnfocused(t *testing.T) {
	backend := &fakeClipboardBackend{}
	f := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(f, []byte("hello"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	encoded, err := clipboard.EncodeFiles([]string{f})
	if err != nil {
		t.Fatalf("EncodeFiles: %v", err)
	}
	backend.set(clipboard.KindFiles, encoded)

	cs, sentCh, _, _ := newTestClipboardSession(t, backend)
	// Even if legacy ClipboardFiles permission were manually forced true, polling must NEVER auto-upload KindFiles.
	cs.permissions.ClipboardFiles = true

	go cs.clipboardLoop()

	// Unfocused wake: must not read or send.
	cs.wakeClipboardSync()
	time.Sleep(60 * time.Millisecond)

	// Focused wake: reads KindFiles, records hash, NEVER sends over Clipboard or starts file upload.
	cs.onSessionWindowFocus()
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		reads, _, _ := backend.stats()
		if reads > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(60 * time.Millisecond)

	select {
	case frame := <-sentCh:
		t.Fatalf("expected zero clipboard frames for KindFiles, got %d bytes", len(frame))
	default:
	}
	cs.clipboardFileMu.Lock()
	activeUpload := cs.clipboardFileCancel != nil
	cs.clipboardFileMu.Unlock()
	if activeUpload {
		t.Fatal("expected zero background clipboard file uploads")
	}
}

func TestClipboardLoopFocusGatedAndWakesImmediatelyOnFocus(t *testing.T) {
	backend := &fakeClipboardBackend{}
	cs, sentCh, _, _ := newTestClipboardSession(t, backend)
	cs.sessionWinFocused.Store(false)

	go cs.clipboardLoop()

	// 1. Copy text while unfocused -> must NOT call ChangeCount/Read or send anything.
	backend.set(clipboard.KindText, []byte("local password while unfocused"))
	cs.wakeClipboardSync()
	time.Sleep(80 * time.Millisecond)

	// 2. Take a PixPin PNG screenshot while still unfocused -> still must NOT read or send.
	pngBytes := makeMinimalPNG(t)
	backend.set(clipboard.KindPNG, pngBytes)
	cs.wakeClipboardSync()
	time.Sleep(80 * time.Millisecond)

	reads, changes, _ := backend.stats()
	if reads != 0 || changes != 0 {
		t.Fatalf("unfocused clipboardLoop must not poll ChangeCount/Read; got reads=%d changes=%d", reads, changes)
	}
	select {
	case frame := <-sentCh:
		t.Fatalf("unfocused clipboardLoop sent unexpected frame (%d bytes)", len(frame))
	default:
	}

	// 3. Focus the session window -> wakes immediately (well under the 500ms ticker) and syncs the latest PNG.
	start := time.Now()
	cs.onSessionWindowFocus()
	select {
	case frame := <-sentCh:
		if elapsed := time.Since(start); elapsed > 350*time.Millisecond {
			t.Fatalf("focus wake took too long (%v); expected immediate wake", elapsed)
		}
		rawKind, payload, err := session.DecodeFrame(frame)
		if err != nil {
			t.Fatalf("DecodeFrame: %v", err)
		}
		if clipboard.Kind(rawKind) != clipboard.KindPNG || !bytes.Equal(payload, pngBytes) {
			t.Fatalf("unexpected synced clipboard frame: kind=%d len=%d", rawKind, len(payload))
		}
	case <-time.After(400 * time.Millisecond):
		t.Fatal("timed out waiting for immediate clipboard sync on window focus")
	}
}

func TestClipboardSyncTogglePausesBothDirectionsAndEmitsControl(t *testing.T) {
	backend := &fakeClipboardBackend{}
	cs, sentCh, ctrlMsgs, ctrlMu := newTestClipboardSession(t, backend)
	cs.sessionWinFocused.Store(true)

	var cancelCalled atomic.Bool
	cs.clipboardFileMu.Lock()
	cs.clipboardFileCancel = func() { cancelCalled.Store(true) }
	cs.clipboardFileMu.Unlock()

	go cs.clipboardLoop()

	// Disable Clipboard sync.
	cs.setClipboardSyncEnabled(false)
	if !cancelCalled.Load() {
		t.Fatal("setClipboardSyncEnabled(false) must cancel active clipboard file transfers")
	}
	ctrlMu.Lock()
	if len(*ctrlMsgs) != 1 || (*ctrlMsgs)[0].Type != protocol.ControlClipboardState || (*ctrlMsgs)[0].Enabled == nil || *(*ctrlMsgs)[0].Enabled {
		ctrlMu.Unlock()
		t.Fatalf("expected ControlClipboardState(false), got %+v", *ctrlMsgs)
	}
	ctrlMu.Unlock()

	// Outbound is paused while disabled.
	backend.set(clipboard.KindText, []byte("copied while paused"))
	cs.wakeClipboardSync()
	time.Sleep(80 * time.Millisecond)
	select {
	case frame := <-sentCh:
		t.Fatalf("outbound clipboard sent while paused (%d bytes)", len(frame))
	default:
	}

	// Inbound handleClipboard is paused while disabled.
	cs.handleClipboard(session.EncodeFrame(byte(clipboard.KindText), []byte("remote while paused")))
	_, _, writes := backend.stats()
	if len(writes) != 0 {
		t.Fatalf("inbound handleClipboard must ignore frames while paused; got %d writes", len(writes))
	}

	// Re-enable Clipboard sync -> emits ControlClipboardState(true) and wakes immediately to sync pending text.
	cs.setClipboardSyncEnabled(true)
	ctrlMu.Lock()
	if len(*ctrlMsgs) != 2 || (*ctrlMsgs)[1].Type != protocol.ControlClipboardState || (*ctrlMsgs)[1].Enabled == nil || !*(*ctrlMsgs)[1].Enabled {
		ctrlMu.Unlock()
		t.Fatalf("expected ControlClipboardState(true), got %+v", *ctrlMsgs)
	}
	ctrlMu.Unlock()

	select {
	case frame := <-sentCh:
		rawKind, payload, err := session.DecodeFrame(frame)
		if err != nil || clipboard.Kind(rawKind) != clipboard.KindText || string(payload) != "copied while paused" {
			t.Fatalf("unexpected resumed outbound frame: kind=%d payload=%q err=%v", rawKind, string(payload), err)
		}
	case <-time.After(400 * time.Millisecond):
		t.Fatal("timed out waiting for outbound clipboard resume")
	}

	// Inbound handleClipboard resumes.
	cs.handleClipboard(session.EncodeFrame(byte(clipboard.KindText), []byte("remote after resume")))
	_, _, writes = backend.stats()
	if len(writes) != 1 || writes[0].kind != clipboard.KindText || string(writes[0].data) != "remote after resume" {
		t.Fatalf("expected inbound clipboard write after resume, got %+v", writes)
	}

	// Revoking Clipboard permission forces clipboardSyncEnabled=false and prevents re-enabling.
	cs.setPermissions(protocol.Permissions{Screen: true})
	if cs.clipboardSyncEnabled.Load() {
		t.Fatal("revoking Clipboard permission must disable clipboardSyncEnabled")
	}
	cs.setClipboardSyncEnabled(true)
	if cs.clipboardSyncEnabled.Load() {
		t.Fatal("setClipboardSyncEnabled(true) must stay false when Clipboard permission is revoked")
	}
}

func TestBuildN4SessionClipboardSyncToggleBridge(t *testing.T) {
	isolateThemeHooksForTest(t)
	backend := &fakeClipboardBackend{}
	cs, _, ctrlMsgs, ctrlMu := newTestClipboardSession(t, backend)
	a := cs.app

	var lastSync bool
	tt := ui.NewTester(func(c *ui.Context) {
		lastSync = a.buildN4SessionState(c, cs, sessionStageStatus{}).ClipboardSync
	}, 800, 600)
	if !lastSync {
		t.Fatal("expected initial N4 ClipboardSync=true")
	}

	act := a.buildN4SessionActions(cs)
	act.ToggleClipboardSync(false)
	tt.Frame()
	if lastSync {
		t.Fatal("expected N4 ClipboardSync=false after ToggleClipboardSync(false)")
	}
	act.ToggleClipboardSync(true)
	tt.Frame()
	if !lastSync {
		t.Fatal("expected N4 ClipboardSync=true after ToggleClipboardSync(true)")
	}

	ctrlMu.Lock()
	defer ctrlMu.Unlock()
	if len(*ctrlMsgs) != 2 || *(*ctrlMsgs)[0].Enabled || !*(*ctrlMsgs)[1].Enabled {
		t.Fatalf("expected false then true ControlClipboardState from N4 toggle, got %+v", *ctrlMsgs)
	}
}

func TestHandleFileSilentlyIgnoresClipboardFilesDisabledAndAllowsNormalFiles(t *testing.T) {
	downloadDir := t.TempDir()
	t.Setenv("DESKPEER_DOWNLOAD_DIR", downloadDir)

	srcDir := t.TempDir()
	clipSrc := filepath.Join(srcDir, "pixpin_temp.png")
	normalSrc := filepath.Join(srcDir, "report.txt")
	if err := os.WriteFile(clipSrc, makeMinimalPNG(t), 0o600); err != nil {
		t.Fatalf("write clipSrc: %v", err)
	}
	if err := os.WriteFile(normalSrc, []byte("normal file content"), 0o600); err != nil {
		t.Fatalf("write normalSrc: %v", err)
	}

	backend := &fakeClipboardBackend{}
	cs, _, ctrlMsgs, ctrlMu := newTestClipboardSession(t, backend)
	a, drain := makeTestAppWithUpdateQueue(t, appearanceLight)
	cs.app = a

	// 1. Send a PurposeClipboard batch -> must be silently dropped by default fail-closed Receiver.
	var clipFrames [][]byte
	if err := filetransfer.SendClipboardBatch(nil, []string{clipSrc}, func(frame []byte) error {
		clipFrames = append(clipFrames, append([]byte(nil), frame...))
		return nil
	}, nil, nil); err != nil {
		t.Fatalf("SendClipboardBatch: %v", err)
	}
	for _, frame := range clipFrames {
		cs.handleFile(frame)
	}
	drain()

	entries, err := os.ReadDir(downloadDir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected zero files written for disabled clipboard batch, found %d", len(entries))
	}
	ctrlMu.Lock()
	if len(*ctrlMsgs) != 0 {
		ctrlMu.Unlock()
		t.Fatalf("expected zero ControlError/ControlFileProgress for disabled clipboard batch, got %+v", *ctrlMsgs)
	}
	ctrlMu.Unlock()
	cs.fileTransfer.mu.Lock()
	transferTone := cs.fileTransfer.tone
	cs.fileTransfer.mu.Unlock()
	if strings.Contains(cs.status, "failed") || transferTone == badgeDanger {
		t.Fatalf("disabled clipboard file must not trigger red error toast/status; status=%q tone=%v", cs.status, transferTone)
	}

	// 2. Send a normal file transfer -> must succeed and emit ControlFileProgress(FileDone=true).
	var normalFrames [][]byte
	if _, err := filetransfer.SendFile(nil, normalSrc, func(frame []byte) error {
		normalFrames = append(normalFrames, append([]byte(nil), frame...))
		return nil
	}, nil, nil); err != nil {
		t.Fatalf("SendFile: %v", err)
	}
	for _, frame := range normalFrames {
		cs.handleFile(frame)
	}
	drain()

	savedBytes, err := os.ReadFile(filepath.Join(downloadDir, "report.txt"))
	if err != nil || string(savedBytes) != "normal file content" {
		t.Fatalf("expected normal file saved to downloadDir, err=%v data=%q", err, string(savedBytes))
	}
	ctrlMu.Lock()
	defer ctrlMu.Unlock()
	foundProgress := false
	for _, m := range *ctrlMsgs {
		if m.Type == protocol.ControlFileProgress && m.FileDone && m.FileName == "report.txt" {
			foundProgress = true
			break
		}
	}
	if !foundProgress {
		t.Fatalf("expected ControlFileProgress(FileDone=true) for normal file, got %+v", *ctrlMsgs)
	}
}

func TestHostApprovalModalOmitsObsoleteFileClipboardToggle(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	a := newSettingsTestApp(appearanceLight)
	a.applyHostApproval(hostsession.ApprovalState{
		SessionID:      "sess-approve-1",
		ControllerID:   "ctrl-1",
		ControllerName: "MacBook Pro",
		Permissions:    protocol.DefaultAttendedPermissions(),
		ExpiresAt:      time.Now().Add(time.Minute).Unix(),
	}, true)

	tt := ui.NewTester(func(c *ui.Context) {
		p := a.resolvePalette(c, false)
		ui.Themed(c, p.uiTheme(c.Preferences())).Fill().Children(func() {
			a.hostApprovalModal(c, p)
		})
	}, 1024, 720)

	for _, want := range []string{"Text & image clipboard", "File transfer", "System audio"} {
		if !tt.HasText(want) {
			t.Fatalf("hostApprovalModal missing %q", want)
		}
	}
	if tt.HasText("File clipboard") {
		t.Fatal("hostApprovalModal must not display obsolete File clipboard toggle")
	}
}
