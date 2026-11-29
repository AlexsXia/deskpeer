package main

import "testing"

func TestRequestVideoFallbackIsIdempotent(t *testing.T) {
	session := &liveSession{videoFallback: make(chan struct{})}
	session.videoRTP.Store(true)
	session.requestVideoFallback()
	session.requestVideoFallback()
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
