package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestVideoFallbackGoesAV1ToVP9ToVP8ThenStops(t *testing.T) {
	session := &liveSession{
		videoChanged: make(chan struct{}, 1),
		videoCodecs:  []protocol.VideoCodec{protocol.VideoCodecAV1, protocol.VideoCodecVP9, protocol.VideoCodecVP8},
	}
	session.videoRTP.Store(true)
	session.setVideoCodec(protocol.VideoCodecAV1)
	if !session.fallbackVideo("av1 encoder failed", protocol.VideoCodecAuto) {
		t.Fatal("AV1 did not fall back to VP9")
	}
	if session.currentVideoCodec() != protocol.VideoCodecVP9 || !session.videoRTP.Load() {
		t.Fatalf("AV1 fallback = %q, want vp9", session.currentVideoCodec())
	}
	if !session.fallbackVideo("vp9 encoder failed", protocol.VideoCodecAuto) {
		t.Fatal("VP9 did not fall back to VP8")
	}
	if session.currentVideoCodec() != protocol.VideoCodecVP8 || !session.videoRTP.Load() {
		t.Fatalf("VP9 fallback = %q, want vp8", session.currentVideoCodec())
	}
	if session.fallbackVideo("vp8 encoder failed", protocol.VideoCodecAuto) {
		t.Fatal("VP8 unexpectedly fell back")
	}
	if session.currentVideoCodec() != protocol.VideoCodecVP8 {
		t.Fatalf("VP8 failure changed active codec to %q", session.currentVideoCodec())
	}
}

func TestVideoFallbackGoesVP9ToVP8ThenStops(t *testing.T) {
	session := &liveSession{
		videoChanged: make(chan struct{}, 1),
		videoCodecs:  []protocol.VideoCodec{protocol.VideoCodecVP9, protocol.VideoCodecVP8},
	}
	session.videoRTP.Store(true)
	session.setVideoCodec(protocol.VideoCodecVP9)
	if !session.fallbackVideo("encoder failed", protocol.VideoCodecAuto) {
		t.Fatal("VP9 did not fall back to VP8")
	}
	if session.currentVideoCodec() != protocol.VideoCodecVP8 || !session.videoRTP.Load() {
		t.Fatal("VP8 fallback did not remain on RTP")
	}
	if session.fallbackVideo("encoder failed", protocol.VideoCodecAuto) {
		t.Fatal("VP8 unexpectedly fell back")
	}
	if session.currentVideoCodec() != protocol.VideoCodecVP8 {
		t.Fatal("VP8 failure changed the active codec")
	}
}

func TestFallbackVideoFromConcurrentSwitchReturnsTrue(t *testing.T) {
	session := &liveSession{
		videoChanged: make(chan struct{}, 1),
		videoCodecs:  []protocol.VideoCodec{protocol.VideoCodecVP9, protocol.VideoCodecVP8},
	}
	session.videoRTP.Store(true)
	session.setVideoCodec(protocol.VideoCodecVP8)
	// Stale VP9 failure after control already switched to VP8 must reconfigure, not terminate video.
	if !session.fallbackVideoFrom(protocol.VideoCodecVP9, "vp9 stopped", protocol.VideoCodecAuto) {
		t.Fatal("stale VP9 failure terminated active VP8 video")
	}
}
func TestFileTransferActiveTracksBothDirections(t *testing.T) {
	session := &liveSession{}
	session.setIncomingFileActive(true)
	if !session.fileTransferActive() {
		t.Fatal("incoming transfer was not active")
	}
	session.setOutgoingFileActive(true)
	session.setIncomingFileActive(false)
	if !session.fileTransferActive() {
		t.Fatal("outgoing transfer ended early")
	}
	session.setOutgoingFileActive(false)
	if session.fileTransferActive() {
		t.Fatal("transfer state remained active")
	}
}
