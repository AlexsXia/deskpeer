package main

import "github.com/pion/webrtc/v4"

func (s *liveSession) readVideoRTCP(sender *webrtc.RTPSender) {
	if sender == nil {
		return
	}
	buffer := make([]byte, 1500)
	for {
		if _, _, err := sender.Read(buffer); err != nil {
			return
		}
	}
}
