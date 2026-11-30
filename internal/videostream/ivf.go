package videostream

import (
	"fmt"
	"io"

	"github.com/pion/webrtc/v4/pkg/media/ivfreader"

	"syngnat.top/deskpeer/internal/protocol"
)

type IVFFrameReader struct {
	codec  protocol.VideoCodec
	reader *ivfreader.IVFReader
}

func NewIVFFrameReader(source io.Reader, codec protocol.VideoCodec) (*IVFFrameReader, error) {
	reader, header, err := ivfreader.NewWith(source)
	if err != nil {
		return nil, fmt.Errorf("read IVF header: %w", err)
	}
	expected := ivfFourCC(codec)
	if expected == "" {
		return nil, fmt.Errorf("unsupported IVF codec %q", codec)
	}
	if header.FourCC != expected {
		return nil, fmt.Errorf("IVF codec is %q, want %q", header.FourCC, expected)
	}
	return &IVFFrameReader{codec: codec, reader: reader}, nil
}

func (r *IVFFrameReader) ReadFrame() ([]byte, error) {
	frame, _, err := r.reader.ParseNextFrame()
	if err != nil {
		return nil, err
	}
	if len(frame) == 0 {
		return nil, io.ErrUnexpectedEOF
	}
	return frame, nil
}

func ivfFourCC(codec protocol.VideoCodec) string {
	switch codec {
	case protocol.VideoCodecVP9:
		return "VP90"
	case protocol.VideoCodecVP8:
		return "VP80"
	case protocol.VideoCodecAV1:
		return "AV01"
	default:
		return ""
	}
}
