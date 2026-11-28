package session

import (
	"encoding/binary"
	"errors"
	"time"
)

const (
	screenMagic      = "DPS1"
	ScreenHeaderSize = 24
)

type ScreenFrame struct {
	Sequence   uint32
	CapturedMS int64
	Width      uint16
	Height     uint16
	MonitorID  uint16
	Flags      byte
	Version    byte
}

func EncodeScreenFrame(sequence uint32, capturedAt time.Time, monitorID, width, height int, jpeg []byte) []byte {
	out := make([]byte, ScreenHeaderSize+len(jpeg))
	copy(out[:4], screenMagic)
	binary.BigEndian.PutUint32(out[4:8], sequence)
	binary.BigEndian.PutUint64(out[8:16], uint64(capturedAt.UnixMilli()))
	binary.BigEndian.PutUint16(out[16:18], clampUint16(width))
	binary.BigEndian.PutUint16(out[18:20], clampUint16(height))
	binary.BigEndian.PutUint16(out[20:22], clampUint16(monitorID))
	out[22] = 0
	out[23] = 1
	copy(out[ScreenHeaderSize:], jpeg)
	return out
}

func DecodeScreenFrame(data []byte) (ScreenFrame, []byte, error) {
	if len(data) < ScreenHeaderSize {
		return ScreenFrame{}, nil, errors.New("screen frame is too short")
	}
	if string(data[:4]) != screenMagic {
		return ScreenFrame{}, nil, errors.New("screen frame magic mismatch")
	}
	header := ScreenFrame{
		Sequence:   binary.BigEndian.Uint32(data[4:8]),
		CapturedMS: int64(binary.BigEndian.Uint64(data[8:16])),
		Width:      binary.BigEndian.Uint16(data[16:18]),
		Height:     binary.BigEndian.Uint16(data[18:20]),
		MonitorID:  binary.BigEndian.Uint16(data[20:22]),
		Flags:      data[22],
		Version:    data[23],
	}
	if header.Version != 1 {
		return ScreenFrame{}, nil, errors.New("unsupported screen frame version")
	}
	if header.Width == 0 || header.Height == 0 {
		return ScreenFrame{}, nil, errors.New("screen frame has invalid dimensions")
	}
	if len(data) == ScreenHeaderSize {
		return ScreenFrame{}, nil, errors.New("screen frame has no image payload")
	}
	return header, data[ScreenHeaderSize:], nil
}

func clampUint16(value int) uint16 {
	if value < 0 {
		return 0
	}
	if value > 65535 {
		return 65535
	}
	return uint16(value)
}
