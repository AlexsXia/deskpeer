package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestVideoFallbackGoesVP9ToVP8ThenJPEG(t *testing.T) {
	session := &liveSession{
		videoFallback: make(chan struct{}),
		videoChanged:  make(chan struct{}, 1),
		videoCodecs:   []protocol.VideoCodec{protocol.VideoCodecVP9, protocol.VideoCodecVP8},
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
		t.Fatal("VP8 unexpectedly remained on RTP")
	}
	if session.videoRTP.Load() {
		t.Fatal("video RTP remained enabled after fallback")
	}
	select {
	case <-session.videoFallback:
	default:
		t.Fatal("fallback channel was not closed")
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
