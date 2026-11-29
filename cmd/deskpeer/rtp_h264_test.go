package main

import "testing"

func TestAcceptH264PacketWaitsForACompleteKeyframe(t *testing.T) {
	waiting := true
	if acceptH264Packet([]byte{0x41, 0x80}, &waiting) {
		t.Fatal("P-frame was accepted before a keyframe")
	}
	if !acceptH264Packet([]byte{0x67, 0x42, 0x00}, &waiting) {
		t.Fatal("SPS was rejected while waiting for a keyframe")
	}
	if !waiting {
		t.Fatal("parameter set cleared the keyframe wait state")
	}
	if acceptH264Packet([]byte{0x7c, 0x05, 0x00}, &waiting) {
		t.Fatal("FU-A continuation without a start bit was accepted")
	}
	if !acceptH264Packet([]byte{0x7c, 0x85, 0x00}, &waiting) {
		t.Fatal("FU-A IDR start was rejected")
	}
	if waiting {
		t.Fatal("FU-A IDR start did not clear the keyframe wait state")
	}
	if !acceptH264Packet([]byte{0x7c, 0x05, 0x01}, &waiting) {
		t.Fatal("FU-A continuation after IDR start was rejected")
	}
}

func TestAcceptH264PacketSTAPAParameterSetsOnly(t *testing.T) {
	waiting := true
	payload := []byte{0x78}
	payload = append(payload, 0x00, 0x02, 0x67, 0x42)
	payload = append(payload, 0x00, 0x02, 0x68, 0xce)
	if !acceptH264Packet(payload, &waiting) {
		t.Fatal("STAP-A with SPS/PPS was rejected")
	}
	if !waiting {
		t.Fatal("STAP-A with only parameter sets cleared the keyframe wait state")
	}
}

func TestAcceptH264PacketSTAPARejectsPartialSlice(t *testing.T) {
	waiting := true
	payload := []byte{0x78}
	payload = append(payload, 0x00, 0x02, 0x67, 0x42)
	payload = append(payload, 0x00, 0x02, 0x41, 0x80)
	if acceptH264Packet(payload, &waiting) {
		t.Fatal("STAP-A containing a P-slice was accepted before a keyframe")
	}
}
