//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/mediaexec"
	"syngnat.top/deskpeer/internal/protocol"
)

var waylandTokenSeq atomic.Uint64

func isWaylandSessionEnv() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("XDG_SESSION_TYPE")), "wayland") ||
		strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) != ""
}

func shouldUseWaylandPipeWire() bool {
	if !isWaylandSessionEnv() {
		return false
	}
	return !strings.EqualFold(strings.TrimSpace(os.Getenv("DESKPEER_CAPTURE_BACKEND")), "x11grab")
}

func waylandGstLaunchArgs(nodeID uint32, width, height, fps int) []string {
	w := max(width, 2) &^ 1
	h := max(height, 2) &^ 1
	rate := max(fps, 1)
	return []string{
		"-q",
		"pipewiresrc",
		"fd=3",
		"path=" + strconv.FormatUint(uint64(nodeID), 10),
		"do-timestamp=true",
		"keepalive-time=500",
		"!",
		"videoconvert",
		"!",
		"videoscale",
		"!",
		fmt.Sprintf("video/x-raw,format=NV12,width=%d,height=%d,framerate=%d/1", w, h, rate),
		"!",
		"fdsink",
		"fd=1",
	}
}

func startVideoCapture(
	ctx context.Context,
	logger *slog.Logger,
	ffmpegPath string,
	codec protocol.VideoCodec,
	encoder string,
	monitor capture.Monitor,
	width, height, fps int,
	relay, fileActive bool,
	scale, maxBitrateKbps int,
	hideCursor bool,
	stderr io.Writer,
) (captureProcess, string, error) {
	if shouldUseWaylandPipeWire() {
		proc, err := startWaylandPipeWireCapture(ctx, ffmpegPath, codec, encoder, width, height, fps, relay, fileActive, scale, maxBitrateKbps, hideCursor, stderr)
		if err == nil {
			return proc, "wayland-pipewire", nil
		}
		if logger != nil {
			logger.Warn("Wayland PipeWire capture unavailable; falling back to x11grab", "err", err)
		}
	}

	args := videoCaptureArgsWithOptions(codec, encoder, monitor, width, height, fps, relay, fileActive, scale, maxBitrateKbps, hideCursor)
	proc, err := startCaptureProcess(ctx, ffmpegPath, args, stderr)
	if err != nil {
		return nil, "", err
	}
	return proc, "x11grab", nil
}

type waylandPortalStream struct {
	conn        *dbus.Conn
	sessionPath dbus.ObjectPath
	nodeID      uint32
	pwFD        *os.File
}

func (p *waylandPortalStream) Close() {
	if p == nil {
		return
	}
	if p.pwFD != nil {
		_ = p.pwFD.Close()
		p.pwFD = nil
	}
	if p.conn != nil {
		if p.sessionPath != "" {
			_ = p.conn.Object("org.freedesktop.portal.Desktop", p.sessionPath).
				Call("org.freedesktop.portal.Session.Close", 0).Err
		}
		_ = p.conn.Close()
		p.conn = nil
	}
}

func startWaylandPipeWireCapture(
	ctx context.Context,
	ffmpegPath string,
	codec protocol.VideoCodec,
	encoder string,
	width, height, fps int,
	relay, fileActive bool,
	scale, maxBitrateKbps int,
	hideCursor bool,
	stderr io.Writer,
) (captureProcess, error) {
	gstPath, err := exec.LookPath("gst-launch-1.0")
	if err != nil {
		return nil, fmt.Errorf("gst-launch-1.0 unavailable: %w", err)
	}
	portal, err := openWaylandScreenCastPortal(ctx, hideCursor)
	if err != nil {
		return nil, err
	}

	w := (max(width, 2) + 1) &^ 1
	h := (max(height, 2) + 1) &^ 1
	ffArgs := videoRawStdinArgs("nv12", w, h, codec, encoder, width, height, fps, relay, fileActive, scale, maxBitrateKbps)

	pipeR, pipeW, err := os.Pipe()
	if err != nil {
		portal.Close()
		return nil, err
	}

	gstCmd := exec.CommandContext(ctx, gstPath, waylandGstLaunchArgs(portal.nodeID, w, h, fps)...)
	gstCmd.ExtraFiles = []*os.File{portal.pwFD}
	gstCmd.Stdout = pipeW
	gstCmd.Stderr = stderr

	ffCmd := exec.CommandContext(ctx, ffmpegPath, ffArgs...)
	mediaexec.ConfigureProcess(ffCmd)
	ffCmd.Stdin = pipeR
	ffCmd.Stderr = stderr
	stdout, err := ffCmd.StdoutPipe()
	if err != nil {
		_ = pipeR.Close()
		_ = pipeW.Close()
		portal.Close()
		return nil, fmt.Errorf("open ffmpeg stdout: %w", err)
	}

	if err := gstCmd.Start(); err != nil {
		_ = pipeR.Close()
		_ = pipeW.Close()
		portal.Close()
		return nil, fmt.Errorf("start gst-launch-1.0: %w", err)
	}
	_ = pipeW.Close()
	if portal.pwFD != nil {
		_ = portal.pwFD.Close()
		portal.pwFD = nil
	}

	if err := ffCmd.Start(); err != nil {
		_ = pipeR.Close()
		if gstCmd.Process != nil {
			_ = gstCmd.Process.Kill()
		}
		_ = gstCmd.Wait()
		portal.Close()
		return nil, fmt.Errorf("start ffmpeg: %w", err)
	}
	_ = pipeR.Close()

	return &waylandCaptureProcess{
		ffCmd:  ffCmd,
		gstCmd: gstCmd,
		stdout: stdout,
		portal: portal,
	}, nil
}

type waylandCaptureProcess struct {
	ffCmd    *exec.Cmd
	gstCmd   *exec.Cmd
	stdout   io.ReadCloser
	portal   *waylandPortalStream
	waitOnce sync.Once
	waitErr  error
}

func (p *waylandCaptureProcess) Stdout() io.ReadCloser { return p.stdout }
func (p *waylandCaptureProcess) Desktop() string       { return "" }

func (p *waylandCaptureProcess) Wait() error {
	p.waitOnce.Do(func() {
		p.waitErr = p.ffCmd.Wait()
		if p.gstCmd != nil {
			if p.gstCmd.Process != nil {
				_ = p.gstCmd.Process.Kill()
			}
			_ = p.gstCmd.Wait()
		}
		if p.portal != nil {
			p.portal.Close()
		}
	})
	return p.waitErr
}

func openWaylandScreenCastPortal(ctx context.Context, hideCursor bool) (*waylandPortalStream, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("connect session dbus: %w", err)
	}
	cleanup := true
	stream := &waylandPortalStream{conn: conn}
	defer func() {
		if cleanup {
			stream.Close()
		}
	}()

	if err := conn.AddMatchSignal(
		dbus.WithMatchInterface("org.freedesktop.portal.Request"),
		dbus.WithMatchMember("Response"),
	); err != nil {
		return nil, fmt.Errorf("subscribe portal response: %w", err)
	}
	sigCh := make(chan *dbus.Signal, 16)
	conn.Signal(sigCh)
	defer conn.RemoveSignal(sigCh)

	portalObj := conn.Object("org.freedesktop.portal.Desktop", dbus.ObjectPath("/org/freedesktop/portal/desktop"))
	portalCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	sessionToken := fmt.Sprintf("deskpeer_sess_%d", waylandTokenSeq.Add(1))
	createOpts := map[string]dbus.Variant{
		"handle_token":         dbus.MakeVariant(nextPortalHandleToken()),
		"session_handle_token": dbus.MakeVariant(sessionToken),
	}
	_, results, err := callPortalRequest(portalCtx, sigCh, func() (dbus.ObjectPath, error) {
		var reqPath dbus.ObjectPath
		call := portalObj.CallWithContext(portalCtx, "org.freedesktop.portal.ScreenCast.CreateSession", 0, createOpts)
		return reqPath, call.Store(&reqPath)
	})
	if err != nil {
		return nil, fmt.Errorf("ScreenCast.CreateSession: %w", err)
	}
	sessStr, _ := results["session_handle"].Value().(string)
	if sessStr == "" {
		return nil, errors.New("ScreenCast.CreateSession returned empty session_handle")
	}
	stream.sessionPath = dbus.ObjectPath(sessStr)

	cursorMode := uint32(2) // Embedded cursor
	if hideCursor {
		cursorMode = 1 // Hidden
	}
	selectOpts := map[string]dbus.Variant{
		"handle_token": dbus.MakeVariant(nextPortalHandleToken()),
		"types":        dbus.MakeVariant(uint32(1)), // Monitor
		"multiple":     dbus.MakeVariant(false),
		"cursor_mode":  dbus.MakeVariant(cursorMode),
	}
	if _, _, err := callPortalRequest(portalCtx, sigCh, func() (dbus.ObjectPath, error) {
		var reqPath dbus.ObjectPath
		call := portalObj.CallWithContext(portalCtx, "org.freedesktop.portal.ScreenCast.SelectSources", 0, stream.sessionPath, selectOpts)
		return reqPath, call.Store(&reqPath)
	}); err != nil {
		return nil, fmt.Errorf("ScreenCast.SelectSources: %w", err)
	}

	startOpts := map[string]dbus.Variant{
		"handle_token": dbus.MakeVariant(nextPortalHandleToken()),
	}
	_, startResults, err := callPortalRequest(portalCtx, sigCh, func() (dbus.ObjectPath, error) {
		var reqPath dbus.ObjectPath
		call := portalObj.CallWithContext(portalCtx, "org.freedesktop.portal.ScreenCast.Start", 0, stream.sessionPath, "", startOpts)
		return reqPath, call.Store(&reqPath)
	})
	if err != nil {
		return nil, fmt.Errorf("ScreenCast.Start: %w", err)
	}
	nodeID, ok := extractPortalNodeID(startResults["streams"])
	if !ok || nodeID == 0 {
		return nil, errors.New("ScreenCast.Start returned no PipeWire stream node")
	}
	stream.nodeID = nodeID

	var unixFD dbus.UnixFD
	if err := portalObj.CallWithContext(portalCtx, "org.freedesktop.portal.ScreenCast.OpenPipeWireRemote", 0, stream.sessionPath, map[string]dbus.Variant{}).Store(&unixFD); err != nil {
		return nil, fmt.Errorf("ScreenCast.OpenPipeWireRemote: %w", err)
	}
	stream.pwFD = os.NewFile(uintptr(unixFD), "pipewire-remote")
	if stream.pwFD == nil {
		return nil, errors.New("ScreenCast.OpenPipeWireRemote returned invalid file descriptor")
	}

	cleanup = false
	return stream, nil
}

func nextPortalHandleToken() string {
	return fmt.Sprintf("deskpeer_req_%d", waylandTokenSeq.Add(1))
}

func callPortalRequest(
	ctx context.Context,
	sigCh <-chan *dbus.Signal,
	invoke func() (dbus.ObjectPath, error),
) (uint32, map[string]dbus.Variant, error) {
	reqPath, err := invoke()
	if err != nil {
		return 0, nil, err
	}
	for {
		select {
		case <-ctx.Done():
			return 0, nil, ctx.Err()
		case sig := <-sigCh:
			if sig == nil || sig.Path != reqPath || len(sig.Body) < 2 {
				continue
			}
			code, _ := sig.Body[0].(uint32)
			results, _ := sig.Body[1].(map[string]dbus.Variant)
			if code != 0 {
				return code, results, fmt.Errorf("portal request rejected (code=%d)", code)
			}
			return code, results, nil
		}
	}
}

func extractPortalNodeID(v dbus.Variant) (uint32, bool) {
	raw := v.Value()
	switch entries := raw.(type) {
	case [][]interface{}:
		for _, entry := range entries {
			if len(entry) == 0 {
				continue
			}
			if id, ok := entry[0].(uint32); ok && id != 0 {
				return id, true
			}
		}
	case []interface{}:
		for _, item := range entries {
			if tuple, ok := item.([]interface{}); ok && len(tuple) > 0 {
				if id, ok := tuple[0].(uint32); ok && id != 0 {
					return id, true
				}
			}
		}
	}
	return 0, false
}
