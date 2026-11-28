package session

import (
	"encoding/binary"
	"errors"
)

const (
	FrameScreen byte = 1
	FrameInput  byte = 2
)

func EncodeFrame(kind byte, payload []byte) []byte {
	out := make([]byte, 5+len(payload))
	out[0] = kind
	binary.BigEndian.PutUint32(out[1:5], uint32(len(payload)))
	copy(out[5:], payload)
	return out
}

func DecodeFrame(data []byte) (byte, []byte, error) {
	if len(data) < 5 {
		return 0, nil, errors.New("frame is too short")
	}
	size := binary.BigEndian.Uint32(data[1:5])
	if int(size) != len(data)-5 {
		return 0, nil, errors.New("frame payload size mismatch")
	}
	return data[0], data[5:], nil
}
