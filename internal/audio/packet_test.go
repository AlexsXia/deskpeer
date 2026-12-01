package audio

import (
	"bytes"
	"testing"
	"time"
)

func TestAudioPacketRoundTrip(t *testing.T) {
	pcm := PCM{SampleRate: 48000, Channels: 2, Sequence: 9, CapturedAt: time.UnixMilli(1795859000123), Data: []byte{1, 0, 2, 0}}
	got, err := DecodePacket(EncodePacket(pcm))
	if err != nil {
		t.Fatal(err)
	}
	if got.SampleRate != pcm.SampleRate || got.Channels != pcm.Channels || got.Sequence != pcm.Sequence || !bytes.Equal(got.Data, pcm.Data) {
		t.Fatalf("decoded = %#v", got)
	}
}

func TestValidatePCMRejectsMisalignedData(t *testing.T) {
	if err := ValidatePCM(PCM{SampleRate: 48000, Channels: 2, Data: []byte{1, 2, 3}}); err == nil {
		t.Fatal("misaligned audio was accepted")
	}
	if err := ValidatePCM(PCM{SampleRate: 48000, Channels: 2, Data: make([]byte, MaxPCMBytes+4)}); err == nil {
		t.Fatal("oversized audio frame was accepted")
	}
}
