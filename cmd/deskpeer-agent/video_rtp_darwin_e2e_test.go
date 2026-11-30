//go:build darwin

package main

import (
	"context"
	"image"
	"os"
	"os/exec"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/h264stream"
	"syngnat.top/deskpeer/internal/mediaexec"
)

func TestDarwinH264CaptureE2E(t *testing.T) {
	if os.Getenv("DESKPEER_H264_E2E") != "1" {
		t.Skip("set DESKPEER_H264_E2E=1 to capture and encode the current screen")
	}
	ffmpeg, err := mediaexec.FindFFmpeg()
	if err != nil {
		t.Skipf("ffmpeg is unavailable: %v", err)
	}
	monitor := capture.Monitor{ID: 0, Bounds: image.Rect(0, 0, 2048, 1152)}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg, h264CaptureArgs(monitor, 1280, 720, 30, false, false, 100)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	accessUnit, err := h264stream.NewAccessUnitReader(stdout).ReadAccessUnit()
	if err != nil {
		t.Fatalf("read H264 access unit: %v", err)
	}
	if len(accessUnit) == 0 {
		t.Fatal("empty H264 access unit")
	}
	var nalTypes []byte
	for i := 0; i+3 < len(accessUnit); i++ {
		if accessUnit[i] == 0 && accessUnit[i+1] == 0 && accessUnit[i+2] == 1 {
			nalTypes = append(nalTypes, accessUnit[i+3]&0x1f)
			i += 2
		}
	}
	t.Logf("first access unit bytes=%d nal_types=%v", len(accessUnit), nalTypes)
	foundIDR := false
	for _, nalType := range nalTypes {
		if nalType == 5 {
			foundIDR = true
			break
		}
	}
	if !foundIDR {
		t.Fatalf("first access unit has no IDR slice: %v", nalTypes)
	}
	packets := h264stream.NewPacketizer(30).Packetize(accessUnit)
	if len(packets) == 0 {
		t.Fatal("first access unit produced no RTP packets")
	}
}
