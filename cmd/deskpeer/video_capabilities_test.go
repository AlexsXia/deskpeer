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
