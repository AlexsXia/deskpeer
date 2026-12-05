package main

import "testing"

func TestHasHardwareAV1Decoder(t *testing.T) {
	if !hasHardwareAV1Decoder(" V....D av1_videotoolbox AV1 (VideoToolbox)") {
		t.Fatal("VideoToolbox AV1 decoder was not detected")
	}
	if !hasHardwareAV1Decoder(" V....D av1_d3d11va AV1 (D3D11VA)") {
		t.Fatal("D3D11VA AV1 decoder was not detected")
	}
	if hasHardwareAV1Decoder(" V..... libdav1d dav1d AV1 decoder\n V....D av1 Alliance for Open Media AV1") {
		t.Fatal("software AV1 decoders were treated as hardware")
	}
}

func TestParseSupportedHardwareDevices(t *testing.T) {
	devices := parseSupportedHardwareDevices("Decoder vp9 [Google VP9]:\n    Supported hardware devices: d3d11va videotoolbox\n")
	if len(devices) != 2 || devices[0] != "d3d11va" || devices[1] != "videotoolbox" {
		t.Fatalf("parseSupportedHardwareDevices = %v", devices)
	}
	if got := selectDesktopHardwareDeviceForOS("windows", devices); got != "d3d11va" {
		t.Fatalf("windows device = %q, want d3d11va", got)
	}
	if got := selectDesktopHardwareDeviceForOS("darwin", devices); got != "videotoolbox" {
		t.Fatalf("darwin device = %q, want videotoolbox", got)
	}
}

func TestSelectDesktopHardwareDeviceForOS(t *testing.T) {
	if got := selectDesktopHardwareDeviceForOS("linux", []string{"vaapi"}); got != "vaapi" {
		t.Fatalf("linux device = %q, want vaapi", got)
	}
	if got := selectDesktopHardwareDeviceForOS("windows", []string{"vaapi"}); got != "" {
		t.Fatalf("windows accepted non-Windows device %q", got)
	}
}
