package videostream

import (
	"fmt"

	"syngnat.top/deskpeer/internal/protocol"
)

// AccessUnit represents a single complete H.264 or HEVC picture in Annex-B
// byte-stream format (each NAL unit prefixed by 0x00000001).
type AccessUnit struct {
	Data       []byte
	IsKeyframe bool
}

var annexBStartCode4 = [4]byte{0x00, 0x00, 0x00, 0x01}

// AnnexBSplitter incrementally splits an H.264 (-f h264) or HEVC (-f hevc)
// Annex-B byte stream into complete Access Units, bundling non-VCL parameter
// sets and prefix SEI messages with their associated VCL slice NAL(s).
type AnnexBSplitter struct {
	codec      protocol.VideoCodec
	buf        []byte
	auBuf      []byte
	hasVCL     bool
	isKeyframe bool
}

// NewAnnexBSplitter constructs a streaming Annex-B Access Unit splitter for
// VideoCodecH264 or VideoCodecHEVC.
func NewAnnexBSplitter(codec protocol.VideoCodec) (*AnnexBSplitter, error) {
	c := protocol.NormalizeVideoCodec(codec)
	if c != protocol.VideoCodecH264 && c != protocol.VideoCodecHEVC {
		return nil, fmt.Errorf("annex-b splitter supports only h264/hevc, got %q", codec)
	}
	return &AnnexBSplitter{
		codec: c,
	}, nil
}

// Reset clears all buffered stream and Access Unit state.
func (s *AnnexBSplitter) Reset() {
	s.buf = s.buf[:0]
	s.auBuf = s.auBuf[:0]
	s.hasVCL = false
	s.isKeyframe = false
}

// Feed appends raw Annex-B bytes and returns any complete Access Units
// delimited by subsequent Access Unit boundaries. Call Flush at stream end to
// emit the trailing Access Unit.
func (s *AnnexBSplitter) Feed(chunk []byte) []AccessUnit {
	if len(chunk) == 0 {
		return nil
	}
	s.buf = append(s.buf, chunk...)

	var out []AccessUnit
	pos, scLen, ok := findAnnexBStartCode(s.buf, 0)
	if !ok {
		// Keep at most 3 trailing bytes in case a start code spans chunk boundaries.
		if len(s.buf) > 3 {
			copy(s.buf[:3], s.buf[len(s.buf)-3:])
			s.buf = s.buf[:3]
		}
		return nil
	}

	consumed := pos
	nalStart := pos + scLen
	for {
		nextPos, nextSCLen, foundNext := findAnnexBStartCode(s.buf, nalStart)
		if !foundNext {
			break
		}
		// If the next start code is a 3-byte 0x000001 preceded by 0x00,
		// findAnnexBStartCode already adjusts nextPos back by 1 to form a 4-byte
		// start code when appropriate (see findAnnexBStartCode).
		nal := s.buf[nalStart:nextPos]
		if len(nal) > 0 {
			if au, emitted := s.pushNAL(nal); emitted {
				out = append(out, au)
			}
		}
		consumed = nextPos
		nalStart = nextPos + nextSCLen
	}

	if consumed > 0 {
		rem := copy(s.buf, s.buf[consumed:])
		s.buf = s.buf[:rem]
	}
	return out
}

// Flush processes any trailing NAL unit remaining in the internal buffer and
// emits all remaining Access Units (0, 1, or 2 if the final NAL began a new AU).
func (s *AnnexBSplitter) Flush() []AccessUnit {
	var out []AccessUnit
	if len(s.buf) > 0 {
		pos, scLen, ok := findAnnexBStartCode(s.buf, 0)
		if ok && pos+scLen < len(s.buf) {
			nal := s.buf[pos+scLen:]
			if au, emitted := s.pushNAL(nal); emitted {
				out = append(out, au)
			}
		}
		s.buf = s.buf[:0]
	}
	if len(s.auBuf) > 0 {
		out = append(out, s.takeCurrentAU())
	} else {
		s.hasVCL = false
		s.isKeyframe = false
	}
	return out
}

// SplitAnnexBAccessUnits splits a complete Annex-B byte slice into Access Units.
func SplitAnnexBAccessUnits(codec protocol.VideoCodec, stream []byte) ([]AccessUnit, error) {
	s, err := NewAnnexBSplitter(codec)
	if err != nil {
		return nil, err
	}
	var out []AccessUnit
	pos, scLen, ok := findAnnexBStartCode(stream, 0)
	if !ok {
		return nil, nil
	}
	nalStart := pos + scLen
	for {
		nextPos, nextSCLen, foundNext := findAnnexBStartCode(stream, nalStart)
		if !foundNext {
			if nalStart < len(stream) {
				if au, emitted := s.pushNAL(stream[nalStart:]); emitted {
					out = append(out, au)
				}
			}
			break
		}
		if nalStart < nextPos {
			if au, emitted := s.pushNAL(stream[nalStart:nextPos]); emitted {
				out = append(out, au)
			}
		}
		nalStart = nextPos + nextSCLen
	}
	if len(s.auBuf) > 0 {
		out = append(out, s.takeCurrentAU())
	}
	return out, nil
}

func (s *AnnexBSplitter) pushNAL(nal []byte) (AccessUnit, bool) {
	if len(nal) == 0 {
		return AccessUnit{}, false
	}
	var emitted AccessUnit
	var hasEmitted bool

	if s.codec == protocol.VideoCodecH264 {
		nalType := nal[0] & 0x1F
		switch {
		case isH264PrefixNonVCL(nalType):
			if s.hasVCL {
				emitted = s.takeCurrentAU()
				hasEmitted = true
			}
		case isH264VCL(nalType):
			// H.264 first_mb_in_slice == 0 iff the first bit of slice header (byte 1) is 1.
			firstMBZero := len(nal) >= 2 && (nal[1]&0x80) != 0
			if s.hasVCL && firstMBZero {
				emitted = s.takeCurrentAU()
				hasEmitted = true
			}
			s.hasVCL = true
			if nalType == 5 { // IDR slice
				s.isKeyframe = true
			}
		}
	} else {
		// HEVC 2-byte NAL unit header.
		nalType := (nal[0] >> 1) & 0x3F
		switch {
		case isHEVCPrefixNonVCL(nalType):
			if s.hasVCL {
				emitted = s.takeCurrentAU()
				hasEmitted = true
			}
		case isHEVCVCL(nalType):
			// HEVC first_slice_segment_in_pic_flag == 1 iff the first bit of byte 2 is 1.
			firstSlice := len(nal) >= 3 && (nal[2]&0x80) != 0
			if s.hasVCL && firstSlice {
				emitted = s.takeCurrentAU()
				hasEmitted = true
			}
			s.hasVCL = true
			if nalType == 19 || nalType == 20 || nalType == 21 { // IDR_W_RADL, IDR_N_LP, CRA_NUT
				s.isKeyframe = true
			}
		}
	}

	s.auBuf = append(s.auBuf, annexBStartCode4[:]...)
	s.auBuf = append(s.auBuf, nal...)
	return emitted, hasEmitted
}

func (s *AnnexBSplitter) takeCurrentAU() AccessUnit {
	data := make([]byte, len(s.auBuf))
	copy(data, s.auBuf)
	au := AccessUnit{
		Data:       data,
		IsKeyframe: s.isKeyframe,
	}
	s.auBuf = s.auBuf[:0]
	s.hasVCL = false
	s.isKeyframe = false
	return au
}

func isH264PrefixNonVCL(nalType uint8) bool {
	// SEI=6, SPS=7, PPS=8, AUD=9, SPS_EXT=13, SUBSET_SPS=15
	return nalType == 6 || nalType == 7 || nalType == 8 || nalType == 9 || nalType == 13 || nalType == 15
}

func isH264VCL(nalType uint8) bool {
	return nalType >= 1 && nalType <= 5
}

func isHEVCPrefixNonVCL(nalType uint8) bool {
	// VPS=32, SPS=33, PPS=34, AUD=35, PREFIX_SEI=39
	return nalType == 32 || nalType == 33 || nalType == 34 || nalType == 35 || nalType == 39
}

func isHEVCVCL(nalType uint8) bool {
	return nalType <= 31
}

// findAnnexBStartCode scans data[from:] for 0x000001 or 0x00000001.
// If a 3-byte 0x000001 is immediately preceded by 0x00 (at >= from), it returns
// the 4-byte start code position and length 4.
func findAnnexBStartCode(data []byte, from int) (pos int, scLen int, ok bool) {
	n := len(data)
	if from < 0 {
		from = 0
	}
	for i := from; i+2 < n; i++ {
		if data[i] == 0x00 && data[i+1] == 0x00 {
			if data[i+2] == 0x01 {
				if i > from && data[i-1] == 0x00 {
					return i - 1, 4, true
				}
				return i, 3, true
			}
			if data[i+2] == 0x00 && i+3 < n && data[i+3] == 0x01 {
				return i, 4, true
			}
		}
	}
	return 0, 0, false
}
