package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"sync"
	"time"
)

const (
	packetMagic      = "DPA1"
	PacketHeaderSize = 24
	FormatPCM16      = 1
	MaxPCMBytes      = 256 << 10
)

type PCM struct {
	SampleRate uint32
	Channels   uint8
	Sequence   uint32
	CapturedAt time.Time
	Data       []byte
}

func EncodePacket(pcm PCM) []byte {
	out := make([]byte, PacketHeaderSize+len(pcm.Data))
	copy(out[:4], packetMagic)
	out[4] = 1
	out[5] = FormatPCM16
	out[6] = pcm.Channels
	out[7] = 0
	binary.BigEndian.PutUint32(out[8:12], pcm.SampleRate)
	binary.BigEndian.PutUint32(out[12:16], pcm.Sequence)
	binary.BigEndian.PutUint64(out[16:24], uint64(pcm.CapturedAt.UnixMilli()))
	copy(out[PacketHeaderSize:], pcm.Data)
	return out
}

func DecodePacket(data []byte) (PCM, error) {
	if len(data) < PacketHeaderSize {
		return PCM{}, errors.New("audio packet is too short")
	}
	if string(data[:4]) != packetMagic {
		return PCM{}, errors.New("audio packet magic mismatch")
	}
	if data[4] != 1 || data[5] != FormatPCM16 {
		return PCM{}, errors.New("unsupported audio packet version or format")
	}
	pcm := PCM{
		Channels:   data[6],
		SampleRate: binary.BigEndian.Uint32(data[8:12]),
		Sequence:   binary.BigEndian.Uint32(data[12:16]),
		CapturedAt: time.UnixMilli(int64(binary.BigEndian.Uint64(data[16:24]))),
		Data:       data[PacketHeaderSize:],
	}
	if err := ValidatePCM(pcm); err != nil {
		return PCM{}, err
	}
	return pcm, nil
}

func ValidatePCM(pcm PCM) error {
	if pcm.Channels != 1 && pcm.Channels != 2 {
		return errors.New("audio must be mono or stereo")
	}
	if pcm.SampleRate < 8000 || pcm.SampleRate > 192000 {
		return errors.New("audio sample rate is outside 8 kHz to 192 kHz")
	}
	if len(pcm.Data) == 0 || len(pcm.Data) > MaxPCMBytes || len(pcm.Data)%(2*int(pcm.Channels)) != 0 {
		return errors.New("audio data is not aligned PCM16 frames")
	}
	return nil
}

type boundedStderr struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *boundedStderr) Write(p []byte) (int, error) {
	const maxStderrBytes = 16 << 10
	b.mu.Lock()
	defer b.mu.Unlock()
	remain := maxStderrBytes - b.buf.Len()
	if remain > 0 {
		if len(p) > remain {
			_, _ = b.buf.Write(p[:remain])
		} else {
			_, _ = b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *boundedStderr) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.TrimSpace(b.buf.String())
}
